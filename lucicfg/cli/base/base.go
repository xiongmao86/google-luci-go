// Copyright 2018 The LUCI Authors.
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
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/maruel/subcommands"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/bazelbuild/buildtools/build"
	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/auth/client/authcli"
	config "go.chromium.org/luci/common/api/luci_config/config/v1"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/flag/stringmapflag"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/lucicfg/buildifier"

	"go.chromium.org/luci/lucicfg"
)

const configName = ".lucicfgfmtrc"

// CommandLineError is used to tag errors related to command line arguments.
//
// Subcommand.Done(..., err) will print the usage string if it finds such error.
type CommandLineError struct {
	error
}

// NewCLIError returns new CommandLineError.
func NewCLIError(msg string, args ...interface{}) error {
	return CommandLineError{fmt.Errorf(msg, args...)}
}

// MissingFlagError is CommandLineError about a missing flag.
func MissingFlagError(flag string) error {
	return NewCLIError("%s is required", flag)
}

// Parameters can be used to customize CLI defaults.
type Parameters struct {
	AuthOptions       auth.Options // mostly for client ID and client secret
	ConfigServiceHost string       // e.g. "luci-config.appspot.com"
}

// Subcommand is a base of all subcommands.
//
// It defines some common flags, such as logging and JSON output parameters,
// and some common methods to report errors and dump JSON output.
//
// It's Init() method should be called from within CommandRun to register
// base flags.
type Subcommand struct {
	subcommands.CommandRunBase

	Meta lucicfg.Meta        // meta config settable via CLI flags
	Vars stringmapflag.Value // all `-var k=v` flags

	params     *Parameters    // whatever was passed to Init
	logConfig  logging.Config // for -log-level, used by ModifyContext
	authFlags  authcli.Flags  // for -service-account-json, used by ConfigService
	jsonOutput string         // for -json-output, used by Done
}

// This is a bitset variable that will be used in GuessConfigFilePath
// The purpose of it is to see if we need to traverse upwards or
// downwards to find a confile file.
type GuessDirection int

const (
	// Upwards will indicate possible config location from given directory
	// Note: upwards is not inclusive while downwards is inclusive
	GuessUpwards   GuessDirection = 1
	GuessDownwards GuessDirection = 2
	GuessBoth      GuessDirection = GuessUpwards | GuessDownwards
)

// ModifyContext implements cli.ContextModificator.
func (c *Subcommand) ModifyContext(ctx context.Context) context.Context {
	return c.logConfig.Set(ctx)
}

// Init registers common flags.
func (c *Subcommand) Init(params Parameters) {
	c.params = &params
	c.Meta = c.DefaultMeta()

	c.logConfig.Level = logging.Info
	c.logConfig.AddFlags(&c.Flags)

	c.authFlags.Register(&c.Flags, params.AuthOptions)
	c.Flags.StringVar(&c.jsonOutput, "json-output", "", "Path to write operation results to.")
}

// DefaultMeta returns Meta values to use by default if not overridden via flags
// or via lucicfg.config(...).
func (c *Subcommand) DefaultMeta() lucicfg.Meta {
	if c.params == nil {
		panic("call Init first")
	}
	return lucicfg.Meta{
		ConfigServiceHost: c.params.ConfigServiceHost,
		ConfigDir:         "generated",
		// Do not enforce formatting and linting by default for now.
		LintChecks: []string{"none"},
	}
}

// AddGeneratorFlags registers c.Meta and c.Vars in the FlagSet.
//
// Used by subcommands that end up executing Starlark.
func (c *Subcommand) AddGeneratorFlags() {
	if c.params == nil {
		panic("call Init first")
	}
	c.Meta.AddFlags(&c.Flags)
	c.Flags.Var(&c.Vars, "var",
		"A `k=v` pair setting a value of some lucicfg.var(expose_as=...) variable, can be used multiple times (to set multiple vars).")
}

// CheckArgs checks command line args.
//
// It ensures all required positional and flag-like parameters are set. Setting
// maxPosCount to -1 indicates there is unbounded number of positional arguments
// allowed.
//
// Returns true if they are, or false (and prints to stderr) if not.
func (c *Subcommand) CheckArgs(args []string, minPosCount, maxPosCount int) bool {
	// Check number of expected positional arguments.
	if len(args) < minPosCount || (maxPosCount >= 0 && len(args) > maxPosCount) {
		var err error
		switch {
		case maxPosCount == 0:
			err = NewCLIError("unexpected arguments %v", args)
		case minPosCount == maxPosCount:
			err = NewCLIError("expecting %d positional argument, got %d instead", minPosCount, len(args))
		case maxPosCount >= 0:
			err = NewCLIError(
				"expecting from %d to %d positional arguments, got %d instead",
				minPosCount, maxPosCount, len(args))
		default:
			err = NewCLIError(
				"expecting at least %d positional arguments, got %d instead",
				minPosCount, len(args))
		}
		c.printError(err)
		return false
	}

	// Check required unset flags. A flag is considered required if its default
	// value has form '<...>'.
	unset := []*flag.Flag{}
	c.Flags.VisitAll(func(f *flag.Flag) {
		d := f.DefValue
		if strings.HasPrefix(d, "<") && strings.HasSuffix(d, ">") && f.Value.String() == d {
			unset = append(unset, f)
		}
	})
	if len(unset) != 0 {
		missing := make([]string, len(unset))
		for i, f := range unset {
			missing[i] = f.Name
		}
		c.printError(NewCLIError("missing required flags: %v", missing))
		return false
	}

	return true
}

// ConfigService returns a wrapper around LUCI Config API.
//
// It is ready for making authenticated RPCs. 'host' is a hostname of the
// service to hit, e.g. "luci-config.appspot.com".
func (c *Subcommand) ConfigService(ctx context.Context, host string) (*config.Service, error) {
	authOpts, err := c.authFlags.Options()
	if err != nil {
		return nil, err
	}
	client, err := auth.NewAuthenticator(ctx, auth.SilentLogin, authOpts).Client()
	if err != nil {
		return nil, err
	}

	svc, err := config.New(client)
	if err != nil {
		return nil, err
	}
	svc.BasePath = fmt.Sprintf("https://%s/_ah/api/config/v1/", host)
	svc.UserAgent = lucicfg.UserAgent
	return svc, nil
}

// Done is called as the last step of processing a subcommand.
//
// It dumps the command result (or an error) to the JSON output file, prints
// the error message and generates the process exit code.
func (c *Subcommand) Done(result interface{}, err error) int {
	err = c.writeJSONOutput(result, err)
	if err != nil {
		c.printError(err)
		return 1
	}
	return 0
}

// printError prints an error to stderr.
//
// Recognizes various sorts of known errors and reports the appropriately.
func (c *Subcommand) printError(err error) {
	if _, ok := err.(CommandLineError); ok {
		fmt.Fprintf(os.Stderr, "Bad command line: %s.\n\n", err)
		c.Flags.Usage()
	} else {
		os.Stderr.WriteString(strings.Join(CollectErrorMessages(err, nil), "\n"))
		os.Stderr.WriteString("\n")
	}
}

// WriteJSONOutput writes result to JSON output file (if -json-output was set).
//
// If writing to the output file fails and the original error is nil, returns
// the write error. If the original error is not nil, just logs the write error
// and returns the original error.
func (c *Subcommand) writeJSONOutput(result interface{}, err error) error {
	if c.jsonOutput == "" {
		return err
	}

	// Note: this may eventually grow to include position in the *.star source
	// code.
	type detailedError struct {
		Message string `json:"message"`
	}
	var output struct {
		Generator string          `json:"generator"`        // lucicfg version
		Error     string          `json:"error,omitempty"`  // overall error
		Errors    []detailedError `json:"errors,omitempty"` // detailed errors
		Result    interface{}     `json:"result,omitempty"` // command-specific result
	}
	output.Generator = lucicfg.UserAgent
	output.Result = result
	if err != nil {
		output.Error = err.Error()
		for _, msg := range CollectErrorMessages(err, nil) {
			output.Errors = append(output.Errors, detailedError{Message: msg})
		}
	}

	// We don't want to create the file if we can't serialize. So serialize first.
	// Also don't escape '<', it looks extremely ugly.
	buf := bytes.Buffer{}
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if e := enc.Encode(&output); e != nil {
		if err == nil {
			err = e
		} else {
			fmt.Fprintf(os.Stderr, "Failed to serialize JSON output: %s\n", e)
		}
		return err
	}

	if e := os.WriteFile(c.jsonOutput, buf.Bytes(), 0666); e != nil {
		if err == nil {
			err = e
		} else {
			fmt.Fprintf(os.Stderr, "Failed write JSON output to %s: %s\n", c.jsonOutput, e)
		}
	}
	return err
}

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
func FindConfigPathFromFilePath(path string, direction GuessDirection) (string, error) {
	var downwardsPath = ""

	if direction&GuessDownwards != 0 {
		//Traverse downwards
		err := filepath.WalkDir(path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				_, err := os.Stat(filepath.Join(path, configName))
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				if err == nil {
					if downwardsPath == "" {
						downwardsPath = path
					} else if downwardsPath != path {
						return errors.New(
							fmt.Sprintf("Found two configs at \n%s\n%s \nPlease remove one of them", downwardsPath, path),
						)
					}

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
		path, upwardsPathErr := findConfigPathUpwards(filepath.Dir(filepath.Dir(path)))

		if upwardsPathErr != nil {
			return "", upwardsPathErr
		}
		upwardsPath = path
	}

	// If we found two configs there must be a mistake
	if upwardsPath != "" && downwardsPath != "" {
		return "", errors.New(
			fmt.Sprintf("Found two configs at \n%s \n%s \nPlease remove one of them",
				upwardsPath, downwardsPath,
			))
	}

	if upwardsPath != "" {
		return upwardsPath, nil
	} else {
		return downwardsPath, nil
	}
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
	longestCommonAncestor := strings.Split(paths[0], "/")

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
