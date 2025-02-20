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

package gitsource

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"go.chromium.org/luci/common/exec"
	"go.chromium.org/luci/common/logging"
)

type RepoCache struct {
	// path/to/<Cache.repoRoot>/<sha256(remoteUrl)
	repoRoot string

	// map ref -> resolved
	lsRemoteCache map[string]string
	lsRemoteMu    sync.RWMutex

	// batchProc is a `git cat-file --batch` process. Interacting with this via
	// batchProcStdin/batchProcStdout needs to hold batchProcMu until the entire
	// response has been consumed from batchProcStdout.
	batchProcMu     sync.Mutex
	batchProc       *exec.Cmd
	batchProcStdin  io.WriteCloser
	batchProcStdout *bufio.Reader
}

func (c *RepoCache) mkGitCmd(ctx context.Context, args []string) *exec.Cmd {
	fullArgs := append([]string{"--git-dir"}, c.repoRoot)
	fullArgs = append(fullArgs, args...)
	ret := exec.CommandContext(ctx, "git", fullArgs...)
	ret.Dir = c.repoRoot
	logging.Infof(ctx, "running: %s", ret)
	return ret
}

func (c *RepoCache) fixCmdErr(cmd *exec.Cmd, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("running %s: %w", cmd, err)
}

// git runs the command, returning an error unless the command succeeded.
func (c *RepoCache) git(ctx context.Context, args ...string) error {
	cmd := c.mkGitCmd(ctx, args)
	return c.fixCmdErr(cmd, cmd.Run())
}

// gitOutput returns the stdout from this git command
func (c *RepoCache) gitOutput(ctx context.Context, args ...string) ([]byte, error) {
	cmd := c.mkGitCmd(ctx, args)
	out, err := cmd.Output()
	return out, c.fixCmdErr(cmd, err)
}

// gitTest returns:
//
//   - (true, nil) if the command succeeded
//   - (false, nil) if the command ran but returned a non-zero exit code.
//   - (false, err) if the command failed to run or ran abnormally.
func (c *RepoCache) gitTest(ctx context.Context, args ...string) (bool, error) {
	cmd := c.mkGitCmd(ctx, args)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		err = nil
	}
	return false, c.fixCmdErr(cmd, err)
}

func (c *RepoCache) setConfigBlock(ctx context.Context, cb configBlock) error {
	versionKey := fmt.Sprintf("%s.gitsourceVersion", cb.section)
	versionStr := strconv.Itoa(cb.version)

	val, err := c.gitOutput(ctx, "config", "get", versionKey)
	if err == nil {
		if string(val[:len(val)-1]) == versionStr {
			return nil // present and correct version
		}
		// need to reset
		if len(val) > 0 {
			if err := c.git(ctx, "config", "remove-section", cb.section); err != nil {
				return err
			}
		}
	} else if err := filterCode(err, 1); err != nil {
		return err
	} else {
		// missing
	}

	for key, value := range cb.config {
		if err := c.git(ctx, "config", "set", fmt.Sprintf("%s.%s", cb.section, key), value); err != nil {
			return err
		}
	}
	return c.git(ctx, "config", "set", versionKey, versionStr)
}

type configBlock struct {
	section string
	config  map[string]string
	version int
}

func filterCode(err error, codes ...int) error {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		ec := exitErr.ExitCode()
		for _, code := range codes {
			if ec == code {
				return nil
			}
		}
	}
	return err
}

var (
	errNoParent = errors.New("extractParent failed to find parent line")
)

// NOTE: rev-parse does not work; it will attempt to fetch the parent.
func (c *RepoCache) extractParent(ctx context.Context, commit string) (string, error) {
	commitData, err := c.gitOutput(ctx, "cat-file", "commit", commit)
	if err != nil {
		return "", err
	}
	lineScanner := bufio.NewScanner(bytes.NewReader(commitData))
	for lineScanner.Scan() {
		line := lineScanner.Text()
		if strings.HasPrefix(line, "parent ") {
			return line[len("parent "):], nil
		}
	}
	return "", errNoParent
}
