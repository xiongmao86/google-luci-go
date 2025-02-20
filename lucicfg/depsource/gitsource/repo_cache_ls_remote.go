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
	"fmt"
)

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
