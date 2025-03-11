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
	"context"
	"os/exec"
	"strings"
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
)

var currentRepoPath string
var currentRepoErr error

func init() {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	var data []byte
	data, currentRepoErr = cmd.Output()
	if currentRepoErr == nil {
		currentRepoPath = strings.TrimSpace(string(data))
	}
}

// for testing, we need a rich source of git history - we know that the current
// repo (the luci-go) repo should be present in all testing scenarios, so we use
// that as the remote.
//
// In the event that we can't actually find the current repo, we skip the test.
func currentRepo(t *testing.T) string {
	if currentRepoErr != nil {
		t.Skipf("cannot resolve current repo path: %s", currentRepoErr.Error())
	}
	return currentRepoPath
}

func currentRepoCache(t *testing.T) *RepoCache {
	cache, err := New(t.TempDir())
	assert.NoErr(t, err)

	ret, err := cache.ForRepo(context.Background(), currentRepo(t))
	assert.NoErr(t, err)

	return ret
}
