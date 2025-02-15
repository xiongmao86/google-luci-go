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
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"go.chromium.org/luci/common/exec"
)

// Cache maintains all state related to an on-disk cache for one or more
// Fetchers.
//
// This is safe to use from multiple goroutines or processes.
type Cache struct {
	ctx context.Context

	rootPath      string
	lsRemoteCache map[string]string
	lsRemoteMu    sync.RWMutex

	batchProcMu     sync.Mutex
	batchProc       *exec.Cmd
	batchProcStdin  io.Writer
	batchProcStdout io.Reader
}

func MakeCache(ctx context.Context, rootPath string) (*Cache, error) {

	exec.CommandContext(ctx, "git", "--git-dir", rootPath, "cat-file", "--batch-check")

}

func (c *Cache) git(args ...string) error {
}

func (c *Cache) gitOutput(args ...string) (string, error) {
}

// returns error if command fails or false if non-zero exit code
func (c *Cache) gitTest(args ...string) (bool, error) {
}

func (c *Cache) setConfigBlock(cb configBlock) error {
	versionKey := fmt.Sprintf("%s._version", cb.section)
	versionStr := strconv.Itoa(cb.version)

	val, err := c.gitOutput("config", "get", versionKey)
	if err == nil {
		// need to add this
	} else if err := filterCode(err, 1); err != nil {
		return err
	} else {
		if val == versionStr {
			return nil // present and correct version
		}
		if err := c.git("config", "remove-section", cb.section); err != nil {
			return err
		}
	}

	for key, value := range cb.config {
		if err := c.git("config", "set", fmt.Sprintf("%s.%s", cb.section, key), value); err != nil {
			return err
		}
	}
	return c.git("config", "set", versionKey, versionStr)
}

func (c *Cache) lsRemote(url, ref string) (remote, fetch_head string, err error) {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s", url, ref)
	remote = base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	c.lsRemoteMu.RLock()
	fetch_head, ok := c.lsRemoteCache[remote]
	c.lsRemoteMu.RUnlock()
	if ok {
		return
	}

	c.lsRemoteMu.Lock()
	defer c.lsRemoteMu.Unlock()
	if fetch_head, ok = c.lsRemoteCache[remote]; ok {
		return
	}

	err = c.setConfigBlock(configBlock{
		section: "remote." + remote,
		config: map[string]string{
			"url":                url,
			"fetch":              fmt.Sprint("+%s:refs/remotes/%s", ref, ref),
			"promisor":           "true",
			"partialclonefilter": "blob:none",
		},
		version: 1,
	})
	if err != nil {
		return
	}

	err = c.git("fetch", "--depth", "1", remote)
	if err != nil {
		return
	}

	fetch_head, err = c.gitOutput(fmt.Sprintf("refs/remotes/%s/%s", remote, ref))
	if err != nil {
		return
	}

	c.lsRemoteCache[remote] = fetch_head
	return
}

type configBlock struct {
	section string
	config  map[string]string
	version int
}

func filterCode(err error, codes ...int) error {
	switch x := err.(type) {
	case nil:
	case *exec.ExitError:
		ec := x.ExitCode()
		for _, code := range codes {
			if ec == code {
				return nil
			}
		}
	}
	return err
}

var (
	errNoParent  = errors.New("extractParent failed to find parent line")
	errBadStatus = errors.New("could not parse status line from git batch")
)

func (c *Cache) extractParent(commit string) (string, error) {
	commitData, err := c.gitOutput("cat-file", "commit", commit)
	if err != nil {
		return "", err
	}
	lineScanner := bufio.NewScanner(strings.NewReader(commitData))
	for lineScanner.Scan() {
		line := lineScanner.Text()
		if strings.HasPrefix(line, "parent ") {
			return line[len("parent "):], nil
		}
	}
	return "", errNoParent
}

func (c *Cache) catFile(commit, path string) ([]byte, error) {
	request := fmt.Sprintf("%s:%s", commit, path)

	combinedData, err := func() (data []byte, err error) {
		c.batchProcMu.Lock()
		defer c.batchProcMu.Unlock()

		if c.batchProc == nil {
			c.batchProc = exec.Command(c.ctx, "git", "--git-dir", c.rootPath, "--batch", "-Z", "--follow-symlinks")

			c.batchProcStdin, err = c.batchProc.StdinPipe()
			if err != nil {
				return nil, err
			}

			c.batchProcStdout, err = c.batchProc.StdoutPipe()
			if err != nil {
				return nil, err
			}
		}

		_, err = fmt.Fprintf(c.batchProcStdin, "%s\x00", request)
		if err != nil {
			c.batchProc.Process.Kill()
			c.batchProc = nil
			return nil, err
		}
		return io.ReadAll(c.batchProcStdout)
	}()
	if err != nil {
		return nil, err
	}

	nullIdx := bytes.IndexByte(combinedData, 0)
	if nullIdx < 0 {
		return nil, fmt.Errorf("status line not terminated with null: %w", errBadStatus)
	}

	// parse status line which is either:
	// <request> <sp> missing
	// <resolved> <type> <size>
	status := combinedData[:nullIdx]
	body := combinedData[nullIdx+1 : len(combinedData)-1]

	// Handle error cases:
	switch {
	case bytes.HasSuffix(status, []byte(" missing")):
		return nil, errors.New(string(status))
	case bytes.HasSuffix(status, []byte(" ambiguous")):
		return nil, errors.New(string(status))
	case bytes.HasPrefix(status, []byte("symlink ")):
		return nil, fmt.Errorf("symlink points out of repo: %q", string(body))
	case bytes.HasPrefix(status, []byte("dangling ")):
		return nil, fmt.Errorf("symlink (transitively?) points to a missing file: %q", string(body))
	case bytes.HasPrefix(status, []byte("loop ")):
		return nil, fmt.Errorf("symlink (transitively?) points to itself (or has >40 hops): %q", string(body))
	case bytes.HasPrefix(status, []byte("notdir ")):
		return nil, fmt.Errorf("symlink (transitively?) uses file as directory: %q", string(body))
	}

	tokens := bytes.Split(status, []byte{' '})
	if len(tokens) != 3 {
		return nil, fmt.Errorf("wrong number of tokens %d in %q: %w", len(tokens), string(status), errBadStatus)
	}
	if kind := tokens[2]; !bytes.Equal(kind, []byte("blob")) {
		return nil, fmt.Errorf("not a blob: %q", string(kind))
	}
	sizeStr := string(tokens[3])
	size, err := strconv.Atoi(sizeStr)
	if err != nil {
		return nil, fmt.Errorf("cannot parse size: %q: %w", sizeStr, errBadStatus)
	}

	if len(body) != size {
		return nil, fmt.Errorf("returned data has wrong length: %d (wanted %d)", len(body), size)
	}

	return body, nil
}
