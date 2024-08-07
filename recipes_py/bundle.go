// Copyright 2024 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package recipespy

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar"
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/format/gitattributes"
	"github.com/go-git/go-git/v5/plumbing/format/gitignore"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/common/system/filesystem"
)

// Bundle creates a hermetically runnable recipe bundle.
//
// This is done by packaging the repo and all dependency repos into a folder
// and then generating an entrypoint script with `-O` override flags to this
// folder.
// Optionally provides dep repos with local override paths to pick up the repo
// from local override instead of repos checked out to .recipe_deps directory
// during the recipe bootstrap process.
//
// The general principle is that the input to bundle is:
//   - a fully bootstrapped recipe repo. All dependency repos specified in
//     recipes.cfg are checked out to .recipe_deps directory under the recipe
//     root dir.
//   - files tagged with the `recipes` gitattribute value (see
//     `git help gitattributes`).
//
// and the output is a runnable folder at `dest` for the named repo.
//
// # Included files
//
// By default, bundle will include all recipes/ and recipe_modules/ files in
// your repo, plus the `recipes.cfg` file, and excluding all json expectation
// files. Recipe bundle also uses the standard `gitattributes` mechanism for
// tagging files within the repo, and will also include these files when
// generating the bundle. In particular, it looks for files tagged with the
// string `recipes`. As an example, you could put this in a `.gitattributes`
// file in your repo:
//
//	*.py       recipes
//	*_test.py -recipes
//
// That would include all .py files, but exclude all _test.py files. See the
// page `git help gitattributes` for more information on how gitattributes work.
//
// The recipe repo to bundle may or may not be a git repo. There is a slight
// difference when bundling a recipe repo that is a git repo that the bundling
// process leverages the git index, so any untracked file will NOT be in the
// final bundle.
func Bundle(ctx context.Context, repoPath string, dest string, overrides map[string]string) error {
	switch {
	case repoPath == "":
		return errors.New("repo path is required")
	case dest == "":
		return errors.New("bundle destination is required")
	}

	mainRepo, err := RepoFromPath(repoPath)
	if err != nil {
		return err
	}
	switch _, err := os.Stat(mainRepo.RecipeDepsPath()); {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("the .recipes_deps directory is missing. recipe repo is not bootstrapped?")
	case err != nil:
		return err
	}
	depRepos, err := calculateDepRepos(mainRepo, overrides)
	if err != nil {
		return err
	}

	if dest, err = prepareDestDir(ctx, dest); err != nil {
		return err
	}
	if err := parallel.FanOutIn(func(workC chan<- func() error) {
		for _, repo := range append([]*Repo{mainRepo}, depRepos...) {
			workC <- func() error {
				return exportRepo(ctx, repo, dest)
			}
		}
	}); err != nil {
		return err
	}
	if err := exportProtos(mainRepo, dest); err != nil {
		return err
	}
	return prepareScripts(mainRepo, depRepos, dest)
}

// calculateDepRepos creates the dep Repos from .recipe_deps directory or
// the overrides.
//
// Returns are sorted by the repo name.
func calculateDepRepos(main *Repo, overrides map[string]string) ([]*Repo, error) {
	depRepos := make([]*Repo, 0, len(main.Spec.GetDeps()))
	for dep := range main.Spec.GetDeps() {
		depRepoPath, overridden := overrides[dep]
		if !overridden {
			depRepoPath = filepath.Join(main.RecipeDepsPath(), dep)
		}
		repo, err := RepoFromPath(depRepoPath)
		if err != nil {
			return nil, err
		}
		depRepos = append(depRepos, repo)
	}
	slices.SortFunc(depRepos, func(left, right *Repo) int {
		return strings.Compare(left.Name(), right.Name())
	})
	return depRepos, nil
}

// prepareDestDir creates the destination dir if it doesn't exists.
//
// It will error if
//   - dest exists but it is not a dir
//   - dest exists and it is a dir but it is not empty
//
// Returns the absolute path to the destination dir.
func prepareDestDir(ctx context.Context, dest string) (string, error) {
	logging.Infof(ctx, "preparing destination directory %q", dest)
	ret, err := filepath.Abs(dest)
	if err != nil {
		return "", fmt.Errorf("failed to convert dest path %q to absolute path: %w", dest, err)
	}

	switch empty, err := filesystem.IsEmptyDir(ret); {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(ret, fs.ModePerm); err != nil {
			return "", fmt.Errorf("failed to create dir %q: %w", ret, err)
		}
	case err != nil:
		return "", err
	case !empty:
		return "", fmt.Errorf("dest path %q exists but the directory is not empty", dest)
	}
	return ret, nil
}

// exportRepo packages the repo to the provided dest.
func exportRepo(ctx context.Context, repo *Repo, dest string) error {
	bundleDest := filepath.Join(dest, repo.Name())
	logging.Infof(ctx, "bundling repo %q to %s", repo.Name(), bundleDest)
	files, err := computeFilesToBundle(repo)
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(bundleDest, f)), 0755); err != nil {
			return fmt.Errorf("failed to create dir: %w", err)
		}
	}
	return parallel.WorkPool(runtime.NumCPU(), func(workC chan<- func() error) {
		for _, f := range files {
			workC <- func() error {
				src := filepath.Join(repo.Path, f)
				info, err := os.Stat(src)
				if err != nil {
					return err
				}
				logging.Debugf(ctx, "bundling file %q in repo %q to %s", f, repo.Name(), bundleDest)
				if err := filesystem.Copy(filepath.Join(bundleDest, f), src, info.Mode().Perm()); err != nil {
					return fmt.Errorf("failed to copy the file %s: %w", f, err)
				}
				return nil
			}
		}
	})
}

func computeFilesToBundle(repo *Repo) ([]string, error) {
	bi, err := mkBundleInclusion(repo)
	if err != nil {
		return nil, err
	}
	var bundleFiles []string
	switch gitRepo, err := git.PlainOpen(repo.Path); {
	case errors.Is(err, git.ErrRepositoryNotExists):
		// Not a git repo. Fallback to filesystem walk
		ignorePatterns, err := gitignore.ReadPatterns(osfs.New(repo.Path), nil)
		if err != nil {
			return nil, err
		}
		gitIgnoreMatcher := gitignore.NewMatcher(ignorePatterns)
		err = filepath.WalkDir(repo.Path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			path, err = filepath.Rel(repo.Path, path)
			if err != nil {
				return fmt.Errorf("failed to compute relative path of %s for base path %s: %w", path, repo.Path, err)
			}

			switch ignored := gitIgnoreMatcher.Match(strings.Split(path, string(filepath.Separator)), d.IsDir()); {
			case ignored && d.IsDir():
				return filepath.SkipDir // not bundling anything in this dir
			case ignored:
				return nil
			case d.IsDir():
				return nil
			}

			switch shouldInclude, err := bi.shouldInclude(path); {
			case err != nil:
				return err
			case shouldInclude:
				bundleFiles = append(bundleFiles, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("failed to open git repo at %q: %w", repo.Path, err)
	default:
		index, err := gitRepo.Storer.Index()
		if err != nil {
			return nil, fmt.Errorf("failed to access the git index: %w", err)
		}
		for _, ent := range index.Entries {
			switch shouldInclude, err := bi.shouldInclude(ent.Name); {
			case err != nil:
				return nil, err
			case shouldInclude:
				bundleFiles = append(bundleFiles, ent.Name)
			}
		}
	}
	return bundleFiles, nil
}

// exportProtos copies the proto files of the given repo to the provided dest.
func exportProtos(repo *Repo, dest string) error {
	depsPath := repo.RecipeDepsPath()
	return fs.WalkDir(os.DirFS(depsPath), filepath.Join("_pb3", "PB"), func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir():
		case filepath.Ext(path) == ".pyc":
		default:
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dest, path)), 0755); err != nil {
				return fmt.Errorf("failed to create dir: %w", err)
			}
			info, err := os.Stat(filepath.Join(depsPath, path))
			if err != nil {
				return err
			}
			if err := filesystem.Copy(filepath.Join(dest, path), filepath.Join(depsPath, path), info.Mode().Perm()); err != nil {
				return err
			}
		}
		return nil
	})
}

var shellScriptTemplate = template.Must(template.New("shell").
	Funcs(template.FuncMap{
		"toSlash": filepath.ToSlash,
	}).
	Parse(`#!/usr/bin/env bash
export PYTHONPATH=${BASH_SOURCE[0]%/*}/recipe_engine
exec vpython3 -u ${BASH_SOURCE[0]%/*}/recipe_engine/recipe_engine/main.py \
 --package ${BASH_SOURCE[0]%/*}/{{.MainRepo.Name}}/{{toSlash .MainRepo.CfgPathRel}} \
 --proto-override ${BASH_SOURCE[0]%/*}/_pb3 \{{range .DepRepos}}
 -O {{.Name}}=${BASH_SOURCE[0]%/*}/{{.Name}} \{{end}}
 {{.Command}}
`))

var batScriptTemplate = template.Must(template.New("bat").
	Funcs(template.FuncMap{
		"toBackwardSlash": func(path string) string {
			return strings.ReplaceAll(path, string(filepath.Separator), `\`)
		},
	}).
	Parse(`@echo off
set PYTHONPATH="%~dp0\recipe_engine"
call vpython3.bat -u "%~dp0\recipe_engine\recipe_engine\main.py" ^
 --package "%~dp0\{{.MainRepo.Name}}\{{toBackwardSlash .MainRepo.CfgPathRel}}" ^
 --proto-override "%~dp0\_pb3" ^{{range .DepRepos}}
 -O {{.Name}}=%~dp0\{{.Name}} ^{{end}}
 {{.Command}}
`))

// prepareScripts creates entrypoint scripts for various platforms.
func prepareScripts(main *Repo, deps []*Repo, dest string) error {
	type Script struct {
		Name     string
		tmpl     *template.Template
		Command  string
		MainRepo *Repo
		DepRepos []*Repo
		perm     fs.FileMode
	}
	for _, script := range []Script{
		{"recipes", shellScriptTemplate, `"$@"`, main, deps, 0744},
		{"recipes.bat", batScriptTemplate, `%*`, main, deps, 0644},
		{"luciexe", shellScriptTemplate, `luciexe "$@"`, main, deps, 0744},
		{"luciexe.bat", batScriptTemplate, `luciexe %*`, main, deps, 0644},
	} {
		f, err := os.OpenFile(filepath.Join(dest, script.Name), os.O_RDWR|os.O_CREATE, script.perm)
		if err != nil {
			return fmt.Errorf("failed to create script %q: %w", script.Name, err)
		}
		defer func() { _ = f.Close() }()
		if err := script.tmpl.Execute(f, script); err != nil {
			return fmt.Errorf("failed to write script %q: %w", script.Name, err)
		}
	}
	return nil
}

const recipesAttrName = "recipes"

// bundleInclusion helps decide whether a file in recipe should be included in
// in the final bundle.
type bundleInclusion struct {
	gitAttrMatcher gitattributes.Matcher
	cfgPath        string
	patterns       []string
}

func mkBundleInclusion(repo *Repo) (*bundleInclusion, error) {
	fs := osfs.New(repo.Path)
	rawMatchAttrs, err := gitattributes.ReadPatterns(fs, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to read git attributes: %w", err)
	}

	// Only keep the attributes for recipes
	recipesMatchAttrs := rawMatchAttrs[:0]
	for _, ma := range rawMatchAttrs {
		for _, attr := range ma.Attributes {
			if attr.Name() == recipesAttrName {
				recipesMatchAttrs = append(recipesMatchAttrs, ma)
			}
		}
	}
	recipeRootPath := repo.RecipesRootPathRel()
	bi := &bundleInclusion{
		gitAttrMatcher: gitattributes.NewMatcher(recipesMatchAttrs),
		cfgPath:        repo.CfgPathRel(),
		patterns: []string{
			// all the recipes stuff
			filepath.ToSlash(filepath.Join(recipeRootPath, "recipes", "**", "*")),
			// all the recipe_modules stuff
			filepath.ToSlash(filepath.Join(recipeRootPath, "recipe_modules", "**", "*")),
			// all the protos in recipe_proto
			filepath.ToSlash(filepath.Join(recipeRootPath, "recipe_proto", "**", "*.proto")),
		},
	}
	return bi, nil
}

func (bi *bundleInclusion) shouldInclude(path string) (bool, error) {
	// exclude all the json expectations
	if filepath.Ext(path) == ".json" && strings.HasSuffix(filepath.Dir(path), ".expected") {
		return false, nil
	}
	if path == bi.cfgPath {
		return true, nil // always keep recipes.cfg
	}
	match, _ := bi.gitAttrMatcher.Match(strings.Split(path, string(filepath.Separator)), []string{recipesAttrName})
	switch attr, ok := match[recipesAttrName]; {
	case !ok:
	case attr.IsSet():
		return true, nil
	case attr.IsUnset():
		return false, nil
	}

	slashPath := filepath.ToSlash(path)
	for _, pat := range bi.patterns {
		switch matched, err := doublestar.Match(pat, slashPath); {
		case err != nil:
			return false, err
		case matched:
			return true, nil
		}
	}
	return false, nil
}
