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
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"go.chromium.org/luci/common/exec"
	"go.chromium.org/luci/common/logging"
)

var errMissingObject = errors.New("object is missing")

type batchProc struct {
	// mkCmd is kind of a weird circular dependency with RepoCache - this is the
	// case because currently batchProc can (theoretically) recover from a crash
	// of `git cat-file --batch` and recreate the command.
	mkCmd func(ctx context.Context, args []string) *exec.Cmd

	lazy bool

	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
}

func (b *batchProc) clearLocked() {
	if b == nil {
		return
	}
	if b.cmd != nil {
		b.cmd.Process.Kill()
	}
	if b.stdin != nil {
		b.stdin.Close()
	}
	b.cmd = nil
	b.stdin = nil
	b.stdout = nil
}

func (b *batchProc) parseCatFileResponseLocked() (kind ObjectKind, data []byte, err error) {
	// first, pull through to the next NULL - this is our status line
	statusBytes, err := b.stdout.ReadBytes(0)
	if err != nil {
		return
	}

	status := string(statusBytes[:len(statusBytes)-1]) // trim off the NULL at the end

	// next, check the end of the status line. This will tell us if we are in an
	// error condition of some kind.
	if strings.HasSuffix(status, " missing") {
		err = errMissingObject
		return
	}
	if strings.HasSuffix(status, " ambiguous") {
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
	_, err = io.ReadFull(b.stdout, data)
	if err != nil {
		err = fmt.Errorf("could not read full data: %w", err)
		return
	}

	byt, err := b.stdout.ReadByte()
	if err != nil {
		err = fmt.Errorf("could not read terminal NULL: %w", err)
		return
	}
	if byt != 0 {
		err = fmt.Errorf("non-NULL followed object data?")
		return
	}
	kind = parseKind(tokens[len(tokens)-2])
	return
}

func (b *batchProc) ensureCatFileBatchProcLocked(ctx context.Context) error {
	if b.cmd == nil {
		var args []string
		if b.lazy {
			args = []string{"cat-file", "--batch", "-Z", "--follow-symlinks"}
		} else {
			args = []string{"--no-lazy-fetch", "cat-file", "--batch", "-Z", "--follow-symlinks"}
		}
		b.cmd = b.mkCmd(ctx, args)

		var err error
		b.stdin, err = b.cmd.StdinPipe()
		if err != nil {
			return err
		}

		var stdoutPipe io.Reader
		stdoutPipe, err = b.cmd.StdoutPipe()
		if err != nil {
			return err
		}
		b.stdout = bufio.NewReader(stdoutPipe)

		if err = b.cmd.Start(); err != nil {
			return err
		}
	}
	return nil
}

func (b *batchProc) catFile(ctx context.Context, request string) (kind ObjectKind, data []byte, err error) {
	kind, data, err = func() (kind ObjectKind, data []byte, err error) {
		defer func() {
			if err != nil {
				b.clearLocked()
			}
		}()

		b.mu.Lock()
		defer b.mu.Unlock()

		if err = b.ensureCatFileBatchProcLocked(ctx); err != nil {
			return
		}

		logging.Infof(ctx, "catFile (lazy:%t) %s", b.lazy, request)
		_, err = fmt.Fprintf(b.stdin, "%s\x00", request)
		if err != nil {
			return
		}
		kind, data, err = b.parseCatFileResponseLocked()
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
