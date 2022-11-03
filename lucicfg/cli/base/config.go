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
	"go.chromium.org/luci/lucicfg/buildifier"
	"google.golang.org/protobuf/encoding/protojson"
)

// ConfigName is the file name we will be using to identify starlark config files
const ConfigName = ".lucicfgfmtrc"

// GuessConfigFilePath first finds the largest common ancestor from the given paths.
//
// paths is the list of all the files which are being processed by the current command
// (usually fmt or lint).
// The most common error here is a config file that is not properly generated/formatted.
// For fmt it will look upwards(inclusive) to find the config file.
// If a config is found downwards(exclusive) that is considered an error because there
// should be one config file per workspace
func GuessConfigFilePath(paths []string) (*build.Rewriter, error) {
	// Find the common ancestor
	commonAncestorPath, err := getCommonAncestor(paths)

	if err != nil {
		return nil, err
	}

	bogusConfigErr := CheckForBogusConfig(commonAncestorPath)

	if bogusConfigErr != nil {
		return nil, bogusConfigErr
	}

	path, err := findConfigPathUpwards(commonAncestorPath)

	if err != nil {
		return nil, err
	}

	// Notify users that a config file was found
	if path != "" {
		fmt.Printf("\nConfig file found at %s\n", path)
	}

	return LoadRewriterFromConfig(filepath.Join(path, ConfigName))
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
	err := filepath.WalkDir(entryPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Skip checking of entry path, downwards is exclusive
		if d.IsDir() && path != entryPath {
			_, err := os.Stat(filepath.Join(path, ConfigName))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			// We should not be finding any config files in subdirectories
			if err == nil {
				return errors.Reason("\nFound a config in a subdirectory<%s> of a star file."+
					"Please move to the highest common ancestor directory - %s\n", path, entryPath).Err()
			}
		}
		return nil
	})

	if err != nil {
		return err
	}

	return nil
}

func findConfigPathUpwards(path string) (string, error) {
	var currentDir = path
	for {
		_, err := os.Stat(filepath.Join(currentDir, ConfigName))

		if err == nil {
			return currentDir, nil
		}

		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		var parent = filepath.Dir(currentDir)

		if _, err := os.Stat(filepath.Join(path, ".git")); err == nil || parent == path {
			return "", nil
		}

		currentDir = parent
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
	var rewriter = &build.Rewriter{
		RewriteSet: []string{
			"listsort",
			"loadsort",
			"formatdocstrings",
			"reorderarguments",
			"editoctal",
		},
	}
	if nameOrdering != nil {
		rewriter.NamePriority = nameOrdering
		rewriter.RewriteSet = append(rewriter.RewriteSet, "callsort")
	}
	return rewriter
}

// LoadRewriterFromConfig will return a rewriter given the path of the
// config file.
//
// Note - if path is an empty string, we will return a default rewriter object
func LoadRewriterFromConfig(path string) (*build.Rewriter, error) {
	var rewriter = rewriterFromConfig(nil)
	if path != "" {
		contents, err := os.ReadFile(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				fmt.Printf("Failed on reading file - %s", path)
				return nil, err
				// Return empty rewriter if file does not exist
			} else {
				return rewriter, nil
			}
		}

		luci := &buildifier.LucicfgFmtConfig{}
		if err := protojson.Unmarshal(contents, luci); err != nil {
			return nil, err
		} else {
			rewriter = rewriterFromConfig(convertOrderingToTable(luci.ArgumentNameOrdering))
		}
		fmt.Printf("\nFound config at %s\n", path)
	}
	return rewriter, nil
}

// getCommonAncestor will return the common ancestor of multiple file paths
// It does this by saying the first string is the current common ancestor. Then,
// it will cross check with all other strings, if they share all directories above,
// it will deem that as common ancestor. If there is a conflict, it will continue
// with a higher level directory as common ancestor.
// Stopping cases are .git files or the highest directory level possible
// Throw error if no  common ancestor is found
func getCommonAncestor(paths []string) (string, error) {
	longestCommonAncestor := strings.Split(paths[0], string(os.PathSeparator))

	// -1 on the iterator because we dont need the file name
	// We also stop at i > 1 because we don't need to check empty string as common ancestor
	for i := len(longestCommonAncestor) - 1; i > 1; i-- {
		currentLongest := strings.Join(longestCommonAncestor[0:i], "/")
		if isCommonAncestor(paths, currentLongest) {
			return currentLongest, nil
		}

		// Stopping case is if we are at git repo and couldnt find it
		if _, err := os.Stat(filepath.Join(currentLongest, ".git")); err == nil {
			return "", errors.Reason("There is no common ancestor for the files. Please fix").Err()
		}
	}

	// Means we reached the top/no git repo eith and we couldn't find a common ancestor, throw an error
	return "", errors.Reason("There is no common ancestor for the files. Please fix").Err()
}

func isCommonAncestor(paths []string, commonAncestor string) bool {
	for _, path := range paths {
		if !strings.HasPrefix(path, commonAncestor) {
			return false
		}
	}
	return true
}
