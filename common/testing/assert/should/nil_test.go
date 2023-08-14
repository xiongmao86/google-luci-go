// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package should

import "testing"

func TestBeNil(t *testing.T) {
	t.Parallel()

	if BeNil(0) != nil {
		t.Error("BeNil(0) should have succeeded")
	}

	if BeNil(1) == nil {
		t.Error("BeNil(1) should have failed")
	}
}

func TestNotBeNil(t *testing.T) {
	t.Parallel()

	if NotBeNil(0) == nil {
		t.Error("NotBeNil(0) should have failed")
	}

	if NotBeNil(1) != nil {
		t.Error("NotBeNil(1) should have succeeded")
	}
}
