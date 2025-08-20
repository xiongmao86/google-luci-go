// Copyright 2025 The LUCI Authors.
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

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func getDir() (string, error) {
	rawDir := ""
	switch len(os.Args) {
	case 0:
		panic("impossible: os.Args must have length at least one")
	case 1:
		// do nothing
	case 2:
		rawDir = os.Args[1]
	default:
		return "", fmt.Errorf("Usage: %s <directory>?\n", os.Args[0])
	}
	return filepath.Abs(rawDir)
}

func main() {
	dir, err := getDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to convert to absolute path: %s\n", err)
		os.Exit(1)
	}
	var totalSize int64
	// TODO(gregorynisbet): WalkDir is more efficient than Walk but stops at directories.
	//
	// Consider writing a better file-system walker that doesn't bother to sort things and uses
	// multiple worker goroutines.
	if err := filepath.Walk(dir, func(path string, info fs.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if !info.IsDir() {
			totalSize += info.Size()
		}
		return nil
	}); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Total size: %d\n", totalSize)
}
