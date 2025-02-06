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

package localonly_test

import (
	"log"
	"os"
	"testing"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/localonly"
)

func TestSkipCI(t *testing.T) {
	// t.Parallel -- can't be parallel, environment variable manipulation
	checkRan := false
	defer func() {
		if !checkRan {
			log.Fatal("TestDontSkipCI was ineffective")
		}
	}()
	didSkip := true

	oldValue := os.Getenv("CI")
	os.Setenv("CI", "1")
	defer os.Setenv("CI", oldValue)

	ftt.Run("try to skip this test", t, func(t *ftt.Test) {
		localonly.Because(t, "b/1")
		didSkip = false
	})

	if !didSkip {
		t.Error("failed to skip :(")
	}
	checkRan = true
}

func TestDontSkipCI(t *testing.T) {
	// t.Parallel -- can't be parallel, environment variable manipulation
	checkRan := false
	defer func() {
		if !checkRan {
			log.Fatal("TestDontSkipCI was ineffective")
		}
	}()
	didSkip := true

	oldValue := os.Getenv("CI")
	os.Setenv("CI", "")
	defer os.Setenv("CI", oldValue)

	ftt.Run("try to skip this test", t, func(t *ftt.Test) {
		localonly.Because(t, "b/1")
		didSkip = false
	})

	if didSkip {
		t.Error("should not have skipped")
	}
	checkRan = true
}
