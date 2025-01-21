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

package proto

import (
	"testing"

	"go.chromium.org/luci/common/proto/internal/testingpb"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestGClone(t *testing.T) {
	message := &testingpb.Simple{Id: 1}
	assert.That(t, message.GetId(), should.Equal[int64](1))
	message2 := GClone(message)
	message2.Id = 90
	assert.That(t, message2.GetId(), should.Equal[int64](90))
	assert.That(t, message.GetId(), should.Equal[int64](1))
}
