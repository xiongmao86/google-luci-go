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
			// Return nil config if path doesn't exist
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

// GetRewriterFunc will return a func that intakes a path. Then it will
// decide the correct Rewriter to use for that path
//
// We will determine the correct rewriter by consulting the lucicfgfmt
// config file that we will attempt to load given the path of it.
// needToFixPath is used for Validate in which the path is the the entire path
// so we will append the lucicfgconfif path to it if necessary.
func GetRewriterFunc(luciConfigPath string) func(path string) (*build.Rewriter, error) {
	return func(path string) (*build.Rewriter, error) {
		luci, err := LoadLucicfgFmtConfig(luciConfigPath)
		if err != nil {
			return nil, err
		}

		// See if the path for the file exist. If it does, great, if not we will
		// attempt to fix it. If any other error, it is fatal
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			path = filepath.Join(filepath.Dir(luciConfigPath), path)
		} else if err != nil {
			return nil, err
		}

		// Write new logic here to utilize name matching
		// Find if there is a match from path.
		pathToOrdering := luci.NameOrderRules

		longestPathMatch := ""

		// Find the path that best matches the one we are processing.
		for _, pathsInDir := range pathToOrdering {
			for _, pathInDir := range pathsInDir.Path {
				// Because all paths are relative, fix them before finding the best match
				potentialPathMatch, err1 := filesystem.GetCommonAncestor(
					[]string{filepath.Join(filepath.Dir(luciConfigPath), pathInDir), path},
					sentinel,
				)
				if err1 != nil {
					return nil, err1
				}
				if len(potentialPathMatch) > len(longestPathMatch) {
					longestPathMatch = potentialPathMatch
				}
			}
		}

		// Otherwise we might have found a match, get the rewriter from it
		for _, pathsInDir := range pathToOrdering {
			for _, pathInDir := range pathsInDir.Path {
				// Located the match, use the naming
				if filepath.Join(filepath.Dir(luciConfigPath), pathInDir) == filepath.Clean(longestPathMatch) {
					// This will cover cases in which there an empty ArgumentNameOrdering and if there are
					// orderings
					if pathsInDir.FunctionArgsSort != nil {
						return rewriterFromConfig(
							convertOrderingToTable(pathsInDir.FunctionArgsSort.ArgumentNameOrdering),
						), nil
					}
				}
			}
		}

		// return empty default if no matches
		return vars.GetDefaultRewriter(), nil
	}

}

// GuessRewriterConfigFunc will find the common ancestor dir from all given paths
// and return a func that returns the correct rewriter from given paths
//
// Will look for a config file upwards(inclusive). If found, it will use to determine
// rewriter properties. It will also look downwards(exclusive) to expose any misplaced
// config files.
func GuessRewriterConfigFunc(paths []string) (func(path string) (*build.Rewriter, error), error) {
	// Find the common ancestor
	commonAncestorPath, err := filesystem.GetCommonAncestor(paths, sentinel)

	if errors.Is(err, filesystem.ErrRootSentinel) {
		// we hit the repo root, just return function that returns default rewriter
		return func(path string) (*build.Rewriter, error) {
			return vars.GetDefaultRewriter(), nil
		}, nil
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
	return GetRewriterFunc(luciConfigPath), nil
}
