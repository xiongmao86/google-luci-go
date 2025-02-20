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
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.chromium.org/luci/common/logging"
)

func (c *RepoCache) clearBatchProcLocked() {
	if c.batchProc != nil {
		c.batchProc.Process.Kill()
	}
	if c.batchProcStdin != nil {
		c.batchProcStdin.Close()
	}
	c.batchProc = nil
	c.batchProcStdin = nil
	c.batchProcStdout = nil
}

func (c *RepoCache) parseCatFileResponseLocked() (kind ObjectKind, data []byte, err error) {
	// first, pull through to the next NULL - this is our status line
	statusBytes, err := c.batchProcStdout.ReadBytes(0)
	if err != nil {
		return
	}

	status := string(statusBytes[:len(statusBytes)-1]) // trim off the NULL at the end

	// next, check the end of the status line. This will tell us if we are in an
	// error condition of some kind.
	if strings.HasSuffix(status, " missing") || strings.HasSuffix(status, " ambiguous") {
		// these have no additional data on the line, just return these directly as
		// an error.
		err = fmt.Errorf("%q", status)
		return
	}

	// All other types end with ... <size> NULL, so read that out now.
	tokens := strings.Split(status, " ")

	size, err := strconv.ParseInt(tokens[len(tokens)-1], 10, 64)
	if err != nil {
		err = fmt.Errorf("could not parse size %q: %w", tokens[len(tokens)-1], err)
		return
	}

	data = make([]byte, size)
	_, err = io.ReadFull(c.batchProcStdout, data)
	if err != nil {
		err = fmt.Errorf("could not read full data: %w", err)
		return
	}

	b, err := c.batchProcStdout.ReadByte()
	if err != nil {
		err = fmt.Errorf("could not read terminal NULL: %w", err)
		return
	}
	if b != 0 {
		err = fmt.Errorf("non-NULL followed object data?")
		return
	}
	kind = parseKind(tokens[len(tokens)-2])
	return
}

func (c *RepoCache) ensureCatFileBatchProcLocked(ctx context.Context) error {
	if c.batchProc == nil {
		c.batchProc = c.mkGitCmd(ctx, []string{
			"cat-file", "--batch", "-Z", "--follow-symlinks"})

		var err error
		c.batchProcStdin, err = c.batchProc.StdinPipe()
		if err != nil {
			return err
		}

		var stdoutPipe io.Reader
		stdoutPipe, err = c.batchProc.StdoutPipe()
		if err != nil {
			return err
		}
		c.batchProcStdout = bufio.NewReader(stdoutPipe)

		if err = c.batchProc.Start(); err != nil {
			return err
		}
	}
	return nil
}

func (c *RepoCache) catFile(ctx context.Context, commit, path string) (kind ObjectKind, data []byte, err error) {
	request := fmt.Sprintf("%s:%s", commit, path)

	kind, data, err = func() (kind ObjectKind, data []byte, err error) {
		defer func() {
			if err != nil {
				c.clearBatchProcLocked()
			}
		}()

		c.batchProcMu.Lock()
		defer c.batchProcMu.Unlock()

		if err = c.ensureCatFileBatchProcLocked(ctx); err != nil {
			return
		}

		logging.Infof(ctx, "catFile %s", request)
		_, err = fmt.Fprintf(c.batchProcStdin, "%s\x00", request)
		if err != nil {
			return
		}
		kind, data, err = c.parseCatFileResponseLocked()
		if err != nil {
			err = fmt.Errorf("bad cat-file request: %q: %w", request, err)
		}
		return
	}()
	if err != nil {
		return UnknownKind, nil, err
	}

	// Handle error cases:
	switch kind {
	case SymlinkKind:
		err = fmt.Errorf("symlink points out of repo: %q", string(data))
	case DanglingSymlinkKind:
		err = fmt.Errorf("symlink (transitively?) points to a missing file: %q", string(data))
	case LoopingSymlinkKind:
		err = fmt.Errorf("symlink (transitively?) points to itself (or has >40 hops): %q", string(data))
	case NotDirSymlinkKind:
		err = fmt.Errorf("symlink (transitively?) uses file as directory: %q", string(data))
	}
	return
}

func (c *RepoCache) catFileBlob(ctx context.Context, commit, path string) ([]byte, error) {
	kind, data, err := c.catFile(ctx, commit, path)
	if err != nil {
		return nil, err
	}
	if kind != BlobKind {
		return nil, fmt.Errorf("not a blob: %s", kind)
	}
	return data, nil
}
