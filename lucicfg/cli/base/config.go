// Copyright 2022 The LUCI Authors.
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

// Package base contains code shared by other CLI subpackages.
package base

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bazelbuild/buildtools/build"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/system/filesystem"
	"go.chromium.org/luci/lucicfg/buildifier"
	"go.chromium.org/luci/lucicfg/vars"
	"google.golang.org/protobuf/encoding/protojson"
)

// ConfigName is the file name we will be used for lucicfg formatting
const ConfigName = ".lucicfgfmtrc"

var sentinel = []string{".git"}

type RewriterGetter func(path string) (*build.Rewriter, error)
type LucicfgFmtConfigLoader func(configPath string) (*buildifier.LucicfgFmtConfig, error)
type RewriterFactory struct {
	lucicfgFmtConfig *buildifier.LucicfgFmtConfig
	path             string
}

// CheckForBogusConfig will look for any config files contained in a subdirectory of entryPath
// (recursively).
//
// Because we intend for there to be at most one config file per workspace, and for that config
// file to be located at the root of the workspace, any such extra config files would be errors.
// Due to the 'stateless' nature of fmt and lint, we search down the directory hierarchy here to
// try to detect such misconfiguration, but in the future when these subcommands become
// stateful (like validate currently is), we may remove this check.
func CheckForBogusConfig(entryPath string) error {
	// Traverse downwards
	if err := filepath.WalkDir(entryPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Skip checking of entry path, downwards is exclusive
		if d.IsDir() && path != entryPath {
			if _, err := os.Stat(filepath.Join(path, ConfigName)); err == nil {
				return errors.Reason(
					"\nFound a config in a subdirectory<%s> of a star file."+
						"Please move to the highest common ancestor directory - %s\n",
					path,
					entryPath).Err()
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	} else {
		return nil
	}
}

func findConfigPathUpwards(path string) (string, error) {
	var currentDir = path
	for {
		if _, err := os.Stat(filepath.Join(currentDir, ConfigName)); err == nil {
			return filepath.Join(currentDir, ConfigName), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		} else {
			var parent = filepath.Dir(currentDir)

			if _, err := os.Stat(filepath.Join(path, ".git")); err == nil || parent == currentDir {
				return "", nil
			}

			currentDir = parent
		}
	}
}

func convertOrderingToTable(nameOrdering []string) map[string]int {
	count := len(nameOrdering)
	table := make(map[string]int, count)
	// This sequentially gives the names a priority value in the range
	// [-count, 0). This ensures that all names have distinct priority
	// values that sort them in the specified order. Since all priority
	// values are less than the default 0, all names present in the
	// ordering will sort before names that don't appear in the ordering.
	for i, n := range nameOrdering {
		table[n] = i - count
	}
	return table
}

func rewriterFromConfig(nameOrdering map[string]int) *build.Rewriter {
	var rewriter = vars.GetDefaultRewriter()
	if nameOrdering != nil {
		rewriter.NamePriority = nameOrdering
		rewriter.RewriteSet = append(rewriter.RewriteSet, "callsort")
	}
	return rewriter
}

// LoadLucicfgFmtConfig will attempt to load a LucicfgFmtConfig
//
// If file doesn't exist, we will give a default config that is empty
func LoadLucicfgFmtConfig(configPath string) (*buildifier.LucicfgFmtConfig, error) {
	if configPath == "" {
		return &buildifier.LucicfgFmtConfig{}, nil
	}
	contents, err := os.ReadFile(configPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Printf("Failed on reading file - %s", configPath)
			return nil, err
		} else {
			return &buildifier.LucicfgFmtConfig{}, nil
		}
	}

	luci := &buildifier.LucicfgFmtConfig{}

	if err := protojson.Unmarshal(contents, luci); err != nil {
		return nil, err
	} else {
		return luci, nil
	}
}

// GetRewriterFactory will attempt to create a RewriterFactory object
//
// If the path doesn't exist, a default rewriterFactory will be generated.
// We will also check if the config file is valid.
func GetRewriterFactory(configPath string) (*RewriterFactory, error) {
	if configPath == "" {
		return GetDefaultRewriterFactory(), nil
	}
	contents, err := os.ReadFile(configPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Printf("Failed on reading file - %s", configPath)
			return nil, err
		} else {
			return GetDefaultRewriterFactory(), nil
		}
	}
	luci := &buildifier.LucicfgFmtConfig{}

	if err := protojson.Unmarshal(contents, luci); err != nil {
		return nil, err
	} else {
		// Check for duplicate paths. If there is, return error
		pathSet := make(map[string]struct{})
		rules := luci.Rules

		for _, rule := range rules {
			for _, pathInDir := range rule.Path {
				if val, ok := pathSet[pathInDir]; ok {
					return nil, errors.Reason(
						"%s is a duplicated path in .lucicfgfmtrc",
						val).Err()
				}
				pathSet[pathInDir] = struct{}{}
			}
		}

		return &RewriterFactory{
			luci,
			configPath,
		}, nil
	}
}

// GetRewriter will return a func that intakes a path. Then it will
// decide the correct Rewriter to use for that path.
//
// We will determine the correct rewriter by consulting the lucicfgfmt
// config file that we will attempt to load given the path of it.
// Note the method signature will pass in values that we need to evaluate
// the correct rewriter.
func (f *RewriterFactory) GetRewriter(path string) (*build.Rewriter, error) {
	luciConfigPathDir := filepath.Dir(f.path)
	rules := f.lucicfgFmtConfig.Rules
	// See if the path for the file exist. If it does, great, we will fix.
	// If not, throw error
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		path = filepath.Join(luciConfigPathDir, path)
	} else if err != nil {
		return nil, err
	}

	longestPathMatch := ""
	var matchingRule *buildifier.LucicfgFmtConfig_Rules

	// Find the path that best matches the one we are processing.
	for _, rule := range rules {
		for _, pathInDir := range rule.Path {
			fixedPathInDir := filepath.Clean(filepath.Join(luciConfigPathDir, pathInDir))
			// Make sure that paths are normalized to use '/'
			if fixedPathInDirAbs, err := filepath.Abs(fixedPathInDir); err != nil {
				return nil, err
			} else {
				fixedPathInDir = fixedPathInDirAbs
			}

			fixedPathInDir = strings.ReplaceAll(fixedPathInDir, "\\", "/")

			commonAncestor, err := filesystem.GetCommonAncestor(
				[]string{fixedPathInDir, path},
				sentinel,
			)

			if err != nil {
				return nil, err
			}

			commonAncestor = filepath.Clean(commonAncestor)
			if len(commonAncestor) > len(longestPathMatch) && commonAncestor == fixedPathInDir {
				longestPathMatch = commonAncestor
				matchingRule = rule
			}
		}
	}
	if matchingRule != nil && matchingRule.FunctionArgsSort != nil {
		return rewriterFromConfig(
			convertOrderingToTable(matchingRule.FunctionArgsSort.Arg),
		), nil
	}

	return vars.GetDefaultRewriter(), nil
}

// GuessRewriterFactoryFunc will find the common ancestor dir from all given paths
// and return a func that returns the rewriter factory.
//
// Will look for a config file upwards(inclusive). If found, it will be used to determine
// rewriter properties. It will also look downwards(exclusive) to expose any misplaced
// config files.
func GuessRewriterFactoryFunc(paths []string) (*RewriterFactory, error) {
	// Find the common ancestor
	commonAncestorPath, err := filesystem.GetCommonAncestor(paths, sentinel)

	if errors.Is(err, filesystem.ErrRootSentinel) {
		// we hit the repo root, just return function that returns default rewriter
		rewriterFactory, err := GetRewriterFactory("")
		if err != nil {
			return nil, err
		}
		return rewriterFactory, nil
	}
	if err != nil {
		// other errors are fatal
		return nil, err
	}
	if err := CheckForBogusConfig(commonAncestorPath); err != nil {
		return nil, err
	}

	luciConfigPath, err := findConfigPathUpwards(commonAncestorPath)
	if err != nil {
		return nil, err
	}
	rewriterFactory, err := GetRewriterFactory(luciConfigPath)
	if err != nil {
		return nil, err
	}

	return rewriterFactory, nil
}

func GetDefaultRewriterFactory() *RewriterFactory {
	return &RewriterFactory{
		&buildifier.LucicfgFmtConfig{},
		"",
	}
}
