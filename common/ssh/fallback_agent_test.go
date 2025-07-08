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

package ssh

import (
	"net"
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestFallbackAgent(t *testing.T) {
	t.Run("ReadMessage", func(t *testing.T) {
		t.Parallel()
		agent := NewFallbackAgent()
		code, bytes, err := agent.ReadMessage()
		assert.NoErr(t, err)
		assert.That(t, code, should.Equal(AgentFailure))
		assert.That(t, any(bytes), should.BeNil)
	})

	t.Run("WriteMessage", func(t *testing.T) {
		t.Parallel()
		agent := NewFallbackAgent()
		err := agent.WriteMessage(AgentMessageCode(0), nil)
		assert.NoErr(t, err)
	})

	t.Run("WriteMessageStruct", func(t *testing.T) {
		t.Parallel()
		agent := NewFallbackAgent()
		err := agent.WriteMessageStruct(AgentMessageCode(0), nil)
		assert.NoErr(t, err)
	})

	t.Run("Close", func(t *testing.T) {
		t.Parallel()
		agent := NewFallbackAgent()
		agent.Close()

		t.Run("ReadMessage", func(t *testing.T) {
			t.Parallel()
			_, _, err := agent.ReadMessage()
			assert.That(t, err, should.Equal(net.ErrClosed))
		})

		t.Run("WriteMessage", func(t *testing.T) {
			t.Parallel()
			err := agent.WriteMessage(AgentMessageCode(0), nil)
			assert.That(t, err, should.Equal(net.ErrClosed))
		})

		t.Run("WriteMessageStruct", func(t *testing.T) {
			t.Parallel()
			err := agent.WriteMessageStruct(AgentMessageCode(0), nil)
			assert.That(t, err, should.Equal(net.ErrClosed))
		})
	})
}
