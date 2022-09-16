// Copyright 2020 The LUCI Authors.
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

// Package fmt implements 'fmt' subcommand.
package fmt

import (
	"bytes"
	"context"
	goErrors "errors"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"sync"

	"github.com/bazelbuild/buildtools/build"
	"github.com/maruel/subcommands"
	"google.golang.org/protobuf/encoding/protojson"

	"go.chromium.org/luci/common/cli"
	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/lucicfg/buildifier"
	"go.chromium.org/luci/lucicfg/cli/base"
)

const configName = ".lucicfgfmtrc"

// Cmd is 'fmt' subcommand.
func Cmd(params base.Parameters) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "fmt [options] [files...]",
		ShortDesc: "applies standard formatting to *.star files",
		LongDesc: `Applies standard formatting to the given Starlark files.

Accepts zero or more paths via positional arguments, where each path is
either a file or a directory. Directories will be searched for *.star files
recursively. If no positional arguments are given, processes *.star files
recursively starting from the current directory.

By default reformats and rewrites improperly formatted files. Pass -dry-run flag
to just check formatting without overwriting files.
`,
		CommandRun: func() subcommands.CommandRun {
			fr := &fmtRun{}
			fr.Init(params)
			fr.Flags.BoolVar(&fr.dryRun, "dry-run", false,
				"If set, just check the formatting without rewriting files and "+
					"return non-zero exit code if some files need to be formatted")
			return fr
		},
	}
}

type fmtRun struct {
	base.Subcommand

	dryRun bool
}

type fmtResult struct {
	// Good is a list of already formatted files.
	Good []string `json:"good,omitempty"`
	// Unformatted is a list of files that still need formatting.
	Unformatted []string `json:"unformatted,omitempty"`
	// Formatted is a list of files formatted during this run.
	Formatted []string `json:"formatted,omitempty"`
	// Failed is a list of files that failed to be formatted.
	Failed []string `json:"failed,omitempty"`
}

func (fr *fmtRun) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	if !fr.CheckArgs(args, 0, -1) {
		return 1
	}
	ctx := cli.GetContext(a, fr, env)
	return fr.Done(fr.run(ctx, args))
}

func (fr *fmtRun) run(ctx context.Context, inputs []string) (*fmtResult, error) {
	files, err := base.ExpandDirectories(inputs)
	if err != nil {
		return nil, err
	}

	l := sync.Mutex{}
	outcomes := make(map[string]string, len(files))

	const (
		outcomeGood        = "good"
		outcomeUnformatted = "needs formatting"
		outcomeFormatted   = "formatted"
		outcomeFailed      = "failure"
	)

	outcome := func(path, val string, err error) {
		l.Lock()
		outcomes[path] = val
		switch {
		case val == outcomeFailed:
			fmt.Fprintf(os.Stderr, "%s: %s\n", path, err)
		case val != outcomeGood:
			fmt.Fprintf(os.Stderr, "%s: %s\n", path, val)
		}
		l.Unlock()
	}

	var folderToConfigMap = make(map[string]*build.Rewriter)
	folderToConfigMapMutex := sync.Mutex{}
	// The visit method will track down all the wanted files within the directory
	errs := buildifier.Visit(base.PathLoader, files, func(path string, body []byte, f *build.File) errors.MultiError {
		folderToConfigMapMutex.Lock()
		rewriter, err := getRewriterForDir(filepath.Dir(f.Path), folderToConfigMap)

		folderToConfigMapMutex.Unlock()

		if err != nil {
			return errors.NewMultiError(err)
		}

		formatted := build.FormatWithRewriter(rewriter, f)

		if bytes.Equal(body, formatted) {
			outcome(path, outcomeGood, nil)
			return nil
		}
		if fr.dryRun {
			outcome(path, outcomeUnformatted, nil)
			return nil
		}
		if err := ioutil.WriteFile(path, formatted, 0666); err != nil {
			outcome(path, outcomeFailed, err)
			return errors.NewMultiError(err)
		}
		outcome(path, outcomeFormatted, nil)
		return nil
	})

	// Preserve the order of files in the output.
	res := fmtResult{}
	for _, p := range files {
		switch outcome := outcomes[p]; outcome {
		case outcomeGood:
			res.Good = append(res.Good, p)
		case outcomeUnformatted:
			res.Unformatted = append(res.Unformatted, p)
		case outcomeFormatted:
			res.Formatted = append(res.Formatted, p)
		case outcomeFailed, "":
			res.Failed = append(res.Failed, p)
			res.Unformatted = append(res.Unformatted, p) // still need to format it
			if outcome == "" {
				fmt.Fprintf(os.Stderr, "%s: skipped due to parsing error\n", p)
			}
		}
	}

	if len(res.Unformatted) > 0 { // only happens in dry run
		errs = append(errs, fmt.Errorf("Some files need formatting"))
	}
	if len(errs) != 0 {
		return &res, errs
	}
	return &res, nil
}

func getRewriterForDir(path string, folderToConfigMap map[string]*build.Rewriter) (*build.Rewriter, error) {
	if rewriter, ok := folderToConfigMap[path]; ok {
		return rewriter, nil
	}

	contents, err := os.ReadFile(filepath.Join(path, configName))

	// If the error is the file does not exist, we need to check if we have
	// reached repo head or we have exhausted our search. If any of those
	// are true, return nil rewriter.
	// If those cases aren't true, recurse to parent to find config.
	if goErrors.Is(err, os.ErrNotExist) {
		var parent = filepath.Dir(path)

		if _, err := os.Stat(filepath.Join(path, ".git")); (err == nil) || (parent == path) {
			rewriter := rewriterFromConfig(nil)
			folderToConfigMap[path] = rewriter
			return rewriter, nil
		} else {
			return getRewriterForDir(parent, folderToConfigMap)
		}
		// If error is nil, it means we have found the config. Use it
	} else if err == nil {
		luci := &LucicfgFmtConfig{}

		if err := protojson.Unmarshal(contents, luci); err != nil {
			return nil, err
		}
		rewriter := rewriterFromConfig(luci)
		folderToConfigMap[path] = rewriter

		return rewriter, nil
	}
	return nil, err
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

func rewriterFromConfig(config *LucicfgFmtConfig) *build.Rewriter {
	var rewriter = &build.Rewriter{
		RewriteSet: []string{
			"listsort",
			"loadsort",
			"formatdocstrings",
			"reorderarguments",
			"editoctal",
		},
	}
	if config != nil {
		rewriter.NamePriority =
			convertOrderingToTable(config.ArgumentNameOrdering)
		rewriter.RewriteSet = append(rewriter.RewriteSet, "callsort")
	}
	return rewriter
}
