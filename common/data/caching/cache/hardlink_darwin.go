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

package cache

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

var cachedMajorVersion int
var cachedMajorVersionOnce sync.Once

func mustMajorVersion() int {
	cachedMajorVersionOnce.Do(func() {
		// This shows output like "12.3" or "10.15.7".
		buf, err := exec.Command("sw_vers", "-productVersion").Output()
		if err != nil {
			panic(fmt.Sprintf("failed to execute sw_vers: %v", err))
		}
		vers := strings.Split(string(buf), ".")
		if len(vers) < 2 {
			panic(fmt.Sprintf("unexpected output from sw_vers: %s", string(buf)))
		}

		cachedMajorVersion, err = strconv.Atoi(vers[0])
		if err != nil {
			panic(fmt.Sprintf("failed to parse version %s: %v", vers[0], err))
		}
	})
	return cachedMajorVersion
}

func hardlink(src, dst string) error {
	// hardlink doesn't work as expected on APFS.
	// Use clonefile instead on macOS 12 or newer.
	// ref: https://crbug.com/1296318#c54
	if mustMajorVersion() >= 12 {
		return unix.Clonefile(src, dst, unix.CLONE_NOFOLLOW|unix.CLONE_NOOWNERCOPY)
	}
	return os.Link(src, dst)
}
