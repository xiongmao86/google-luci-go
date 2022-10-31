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

const configName = ".lucicfgfmtrc"

// This is a bitset variable that will be used in GuessConfigFilePath
// The purpose of it is to see if we need to traverse upwards or
// downwards to find a confile file.
type GuessDirection int

const (
	// Upwards will indicate possible config location from given directory
	// Note: upwards is inclusive while downwards is exclusive
	GuessUpwards   GuessDirection = 1
	GuessDownwards GuessDirection = 2
	GuessBoth      GuessDirection = GuessUpwards | GuessDownwards
)

// GuessConfigFilePath first finds the closest common ancestor from the given paths
// Paths will represent all the files that will be impacted by the found config file
// GuessDirection is a bitset and will be used to search upwards/downwards or both from
// the given common ancestor.
// The most common error here is a config file that is not properly generated/formatted.
func GuessConfigFilePath(paths []string, direction GuessDirection) (string, error) {

	// Find the common ancestor
	commonAncestorPath, commonAncestorPathError := getCommonAncestor(paths)

	if commonAncestorPathError != nil {
		return "", commonAncestorPathError
	}

	foundPath, err := FindConfigPathFromFilePath(commonAncestorPath, direction)

	if err != nil {
		return "", err
	}

	// It is okay to find no configs, we will just notify the user and proceed
	if foundPath != "" {
		fmt.Printf("\nConfig file found at %s\n", foundPath)
	}

	return foundPath, nil
}

// FindConfigPathFromFilePath will return empty string if no config is found.
func FindConfigPathFromFilePath(entryPath string, direction GuessDirection) (string, error) {
	if direction&GuessDownwards != 0 {
		//Traverse downwards
		err := filepath.WalkDir(entryPath, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// Skip checking of entry path
			if d.IsDir() && path != entryPath {
				_, err := os.Stat(filepath.Join(path, configName))
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				// We should not be finding any config files in subdirectories
				if err == nil {
					return errors.New(
						fmt.Sprintf("\nFound a config in a subdirectory<%s> of a star file."+
							"Please move to the highest common ancestor directory - %s\n", path, entryPath),
					)
				}
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	var upwardsPath = ""

	if direction&GuessUpwards != 0 {
		// We want to traverse upwards too to see if we can find another config file there.
		// To do this we will use a helper function that has stopping cases
		// Skip current directory because we have already searched it
		path, upwardsPathErr := findConfigPathUpwards(entryPath)

		if upwardsPathErr != nil {
			return "", upwardsPathErr
		}
		upwardsPath = path
	}

	return upwardsPath, nil
}

func findConfigPathUpwards(path string) (string, error) {
	var parent = filepath.Dir(path)
	_, err := os.ReadFile(filepath.Join(path, configName))
	// Doesn't exist
	if errors.Is(err, os.ErrNotExist) {
		// If we reached the top stop searching
		if _, err := os.Stat(filepath.Join(path, ".git")); (err == nil) || (parent == path) {
			return "", nil
		}
		return findConfigPathUpwards(parent)
		// No error, found the config we want so return the path
	} else if err == nil {
		return path, nil
	}
	// Last condition is that there was an error with ReadFile
	return "", err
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

// LoadRewriterFromConfig will return a config file given the path(dir location)
// of the config file. The only possible error here should be that the file is
// not correctly formatted. We do not expect to give this method an incorrect path.
// Note - if path is an empty string, we will return a default rewriter object
func LoadRewriterFromConfig(path string) (*build.Rewriter, error) {
	var rewriter = rewriterFromConfig(nil)
	if path != "" {
		contents, err := os.ReadFile(filepath.Join(path, configName))
		if err != nil {
			fmt.Printf("Failed on reading file - %s", path)
			return nil, err
		}
		luci := &buildifier.LucicfgFmtConfig{}
		if err := protojson.Unmarshal(contents, luci); err != nil {
			return nil, err
		} else {
			rewriter = rewriterFromConfig(convertOrderingToTable(luci.ArgumentNameOrdering))
		}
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
			return "", errors.New("There is no common ancestor for the files. Please fix")
		}
	}

	// Means we reached the top/no git repo eith and we couldn't find a common ancestor, throw an error
	return "", errors.New("There is no common ancestor for the files. Please fix")
}

func isCommonAncestor(paths []string, commonAncestor string) bool {
	for _, path := range paths {
		if !strings.HasPrefix(path, commonAncestor) {
			return false
		}
	}
	return true
}
