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

package fmt

import (
	"fmt"
	"io/ioutil"
	"os"

	"github.com/bazelbuild/buildtools/build"
	"google.golang.org/protobuf/encoding/protojson"
)

func getRewriterFromFile(path string) build.Rewriter {
	var file, _ = ioutil.ReadFile(path)

	luci := LucicfgFmtConfig{}
	err := protojson.Unmarshal(file, luci.ProtoReflect().Interface())

	if err != nil {
		fmt.Printf("Error %s - unmarshalling lucicfgfmtrc file - %s Ending run \n", err, path)
		os.Exit(1)
	}

	rewriter, _ := rewriterFromConfig(&luci)
	return rewriter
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

func rewriterFromConfig(config *LucicfgFmtConfig) (build.Rewriter, error) {
	rewriter := &build.Rewriter{
		Rewrites: &build.RewriteSet{
			Names: []string{"listsort",
				"loadsort",
				"formatdocstrings",
				"reorderarguments",
				"editoctal",
			},
		},
	}
	if config != nil {
		rewriter.NamePriority =
			convertOrderingToTable(config.ArgumentNameOrdering)
		rewriter.Rewrites.Names =
			append(rewriter.Rewrites.Names, "callsort")
	}
	return *rewriter, nil
}
