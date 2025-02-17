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
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/exec"
	"go.chromium.org/luci/common/logging"
)

// Cache maintains all state related to an on-disk cache for one or more
// Fetchers.
//
// This is safe to use from multiple goroutines or processes.
//
// Because of the way that git promisors work, we need to keep a separate bare
// repo for each remote - specifically, if you configure multiple promisors in
// the same repo, git will assume that ALL of them potentially have a view of
// the whole repo content, and will ask each of them, in the order they appear
// in gitconfig, for missing objects.
//
// We expect to have multiple, unrelated, remotes, so we need to keep it
// separated.
type Cache struct {
	cacheRoot string

	repos   map[string]*RepoCache
	reposMu sync.RWMutex
}

func New(cacheRoot string) (*Cache, error) {
	if cleaned := filepath.Clean(cacheRoot); cacheRoot != cleaned {
		return nil, fmt.Errorf("cacheRoot is not clean: %q (cleaned=%q)", cacheRoot, cleaned)
	}
	if !filepath.IsAbs(cacheRoot) {
		return nil, fmt.Errorf("cacheRoot is not absolute: %q", cacheRoot)
	}
	return &Cache{cacheRoot: cacheRoot}, os.MkdirAll(cacheRoot, 0777)
}

func (c *Cache) ForRepo(ctx context.Context, url string) (*RepoCache, error) {
	if c.cacheRoot == "" {
		return nil, errors.New("gitsource.Cache must be constructed with gitsource.New")
	}

	c.reposMu.RLock()
	cur := c.repos[url]
	c.reposMu.RUnlock()
	if cur != nil {
		return cur, nil
	}

	c.reposMu.Lock()
	defer c.reposMu.Unlock()
	if cur := c.repos[url]; cur != nil {
		return cur, nil
	}

	h := sha256.New()
	io.WriteString(h, url)
	id := base64.RawURLEncoding.EncodeToString(h.Sum(nil))

	ret := &RepoCache{repoRoot: filepath.Join(c.cacheRoot, id)}

	if err := os.MkdirAll(ret.repoRoot, 0777); err != nil {
		return nil, fmt.Errorf("making root dir: %w", err)
	}

	if err := ret.git(ctx, "init", "--bare"); err != nil {
		return nil, fmt.Errorf("failed to init repoRoot %q: %w", ret.repoRoot, err)
	}

	err := ret.setConfigBlock(ctx, configBlock{
		section: "remote.origin",
		config: map[string]string{
			"url":                url,
			"fetch":              "+refs/*:refs/*",
			"promisor":           "true",
			"partialclonefilter": "blob:none",
		},
		version: 1,
	})
	if err != nil {
		return nil, err
	}

	// We can't ensure that the commits we fetch are reachable from the refs
	// - it's easiest to just disable GC for now.
	if err := ret.git(ctx, "config", "gc.auto", "0"); err != nil {
		return nil, err
	}

	if c.repos == nil {
		c.repos = make(map[string]*RepoCache)
	}
	c.repos[url] = ret
	return ret, nil
}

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

func (c *RepoCache) lsRemote(ctx context.Context, ref string) (fetch_head string, err error) {
	c.lsRemoteMu.RLock()
	fetch_head, ok := c.lsRemoteCache[ref]
	c.lsRemoteMu.RUnlock()
	if ok {
		return
	}

	c.lsRemoteMu.Lock()
	defer c.lsRemoteMu.Unlock()
	if fetch_head, ok = c.lsRemoteCache[ref]; ok {
		return
	}

	err = c.git(ctx, "fetch", "--depth", "1", "--filter=tree:0", "origin", fmt.Sprintf("+%s:%s", ref, ref))
	if err != nil {
		return
	}

	fetch_headBytes, err := c.gitOutput(ctx, "rev-parse", ref)
	if err != nil {
		return
	}

	if c.lsRemoteCache == nil {
		c.lsRemoteCache = make(map[string]string)
	}
	fetch_head = string(fetch_headBytes[:len(fetch_headBytes)-1])
	c.lsRemoteCache[ref] = fetch_head
	return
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

//go:generate stringer -type=ObjectKind
type ObjectKind int

const (
	UnknownKind ObjectKind = iota
	CommitKind
	BlobKind
	TreeKind

	SymlinkKind
	DanglingSymlinkKind
	LoopingSymlinkKind
	NotDirSymlinkKind
)

var kindMap = map[string]ObjectKind{
	"commit":   CommitKind,
	"blob":     BlobKind,
	"tree":     TreeKind,
	"symlink":  SymlinkKind,
	"dangling": DanglingSymlinkKind,
	"loop":     LoopingSymlinkKind,
	"notdir":   NotDirSymlinkKind,
}

func parseKind(data string) ObjectKind {
	// 0 val is unknownKind, so missing strings will be unknownKind
	return kindMap[data]
}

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

func (c *RepoCache) prefetchMultiple(ctx context.Context, objectids []string) error {
	// You would hope that `cat-file --batch-check --buffer` would be sufficient
	// to efficiently fetch all these objects, but you would be incorrect (at
	// least as of git 2.48.1). Doing this will have `cat-file` serially issue
	// fetches for each individual object.
	//
	// Instead, launch a separate `cat-file -e` for each object id from a pool :/.
	/*
		cmd := c.mkGitCmd(ctx, []string{
			"cat-file", "--batch-check", "--buffer", "-Z"})
		buf := &bytes.Buffer{}
		for _, oid := range objectids {
			fmt.Fprintf(buf, "%s\x00", oid)
		}
		cmd.Stdin = buf
		return cmd.Run()
	*/

	// take 2 just did a plain parallel cat-file, but even this was quite slow
	/*
		grp, ctx := errgroup.WithContext(ctx)
		grp.SetLimit(2 * runtime.NumCPU())
		for _, oid := range objectids {
			grp.Go(func() error {
				return c.git(ctx, "cat-file", "-e", oid)
			})
		}
		return grp.Wait()
	*/

	cmd := c.mkGitCmd(ctx, []string{"--no-lazy-fetch", "cat-file", `--batch-check="OK"`, "-Z"})
	cmd.Stdin = strings.NewReader(strings.Join(objectids, "\x00") + "\x00")
	result, err := cmd.Output()
	if err != nil {
		return err
	}
	reader := bufio.NewReader(bytes.NewReader(result))
	toFetch := stringset.New(10)
	for {
		line, err := reader.ReadBytes(0)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if bytes.HasSuffix(line, []byte(" missing\x00")) {
			resolved, err := c.gitOutput(ctx, "rev-parse", string(line[:bytes.IndexByte(line, ' ')]))
			if err != nil {
				return err
			}
			toFetch.Add(string(resolved))
		}
	}

	if toFetch.Len() > 0 {
		fmt.Println("FETCHING", toFetch)

		// now fire off a single fetch to pull all of these hashes in.
		cmd = c.mkGitCmd(ctx, []string{
			"-c", "fetch.negotiationAlgorithm=noop", "fetch", "origin", "--no-tags", "--no-write-fetch-head", "--stdin"})
		cmd.Stdin = strings.NewReader(strings.Join(toFetch.ToSlice(), ""))
		if err := cmd.Run(); err != nil {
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

type treeEntry struct {
	mode int64
	kind ObjectKind
	hash string
}
type tree map[string]treeEntry

func (c *RepoCache) catFileTree(ctx context.Context, commit, path string) (tree, error) {
	kind, data, err := c.catFile(ctx, commit, path)
	if err != nil {
		return nil, err
	}
	if kind != TreeKind {
		return nil, fmt.Errorf("not a tree: %s", kind)
	}

	ret := make(tree)

	// parse the tree
	reader := bufio.NewReader(bytes.NewReader(data))
	for {
		modeName, err := reader.ReadBytes(0)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("could not read until null")
		}
		hash := make([]byte, 20)
		if _, err := io.ReadFull(reader, hash); err != nil {
			return nil, fmt.Errorf("could not read hash")
		}

		modeIdx := bytes.IndexByte(modeName, ' ')
		if modeIdx < 0 {
			return nil, fmt.Errorf("could not parse modeName: %q", modeName)
		}

		modeStr := string(modeName[:modeIdx])
		// Skip leading space and trailing NULL
		nameStr := string(modeName[modeIdx+1 : len(modeName)-1])

		mode, err := strconv.ParseInt(modeStr, 8, 64)
		if err != nil {
			return nil, fmt.Errorf("could not parse mode: %q", modeStr)
		}

		kind := UnknownKind
		if (mode & 040000) != 0 {
			kind = TreeKind
		} else if (mode & 012000) != 0 {
			kind = SymlinkKind
		} else if (mode & 0100777) == mode {
			kind = BlobKind
		}

		// trim off null byte from name
		ret[nameStr] = treeEntry{mode, kind, hex.EncodeToString(hash)}
	}

	return ret, nil
}

func (c *RepoCache) catFileTreeRecursive(ctx context.Context, commit, repoRelPath string) (tree, error) {
	ret := make(tree)

	toProcess := []string{repoRelPath}
	for len(toProcess) > 0 {
		item := toProcess[0]
		toProcess = toProcess[1:]

		tree, err := c.catFileTree(ctx, commit, item)
		if err != nil {
			return nil, err
		}

		for name, entry := range tree {
			key := path.Join(item, name)
			ret[key] = entry
			if entry.kind == TreeKind {
				toProcess = append(toProcess, key)
			}
		}
	}

	return ret, nil
}
