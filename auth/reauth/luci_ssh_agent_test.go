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

package reauth

import (
	"io"
	"log"
	"net"
	"sync"
	"testing"

	"go.chromium.org/luci/common/ssh"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

type fallbackDialer struct{}

func (_ fallbackDialer) Dial() ssh.SSHAgentChannel {
	return ssh.NewSSHAgentAlwaysReplyFailure()
}

type proxyDialer struct {
	connections chan ssh.SSHAgentChannel
}

func (p proxyDialer) Dial() ssh.SSHAgentChannel {
	s, c := net.Pipe()
	p.connections <- ssh.NewSSHAgentChannel(s)
	return ssh.NewSSHAgentChannel(c)
}

func (p proxyDialer) getConnection() ssh.SSHAgentChannel {
	return <-p.connections
}

func newProxyDialer() proxyDialer {
	return proxyDialer{
		connections: make(chan ssh.SSHAgentChannel, 1),
	}
}

type testUpstreamDialer interface {
	Dial() ssh.SSHAgentChannel
}

func newTestAgentAndClient(
	dispatcher map[string]LuciSSHAgentExtensionHandler,
	dialer testUpstreamDialer,
	wg *sync.WaitGroup,
) (LuciSSHAgent, ssh.SSHAgentChannel) {
	agent := LuciSSHAgent{
		dispatcher:     dispatcher,
		listener:       nil,
		cleanupFns:     []func(){},
		upstreamDialer: dialer,
		log:            log.New(io.Discard, "", 0),
	}

	s, c := net.Pipe()
	go func() {
		defer wg.Done()
		agent.handleClient(c)
	}()

	return agent, ssh.NewSSHAgentChannel(s)
}

func TestHandleClient(t *testing.T) {
	const (
		succeedExtension = "echo@go.chromium.org"
		failExtension    = "fail@go.chromium.org"
		otherExtension   = "other@example.com"
	)

	dispatcher := map[string]LuciSSHAgentExtensionHandler{
		succeedExtension: func(p []byte) (uint8, []byte) {
			return ssh.SSHAgentSuccess, p
		},
		failExtension: func(p []byte) (uint8, []byte) {
			return ssh.SSHAgentExtensionFailure, []byte(failExtension)
		},
	}

	t.Run("Extension dispatch", func(t *testing.T) {
		t.Parallel()
		t.Run("succeed response", func(t *testing.T) {
			t.Parallel()
			var wg sync.WaitGroup
			wg.Add(2)
			_, client := newTestAgentAndClient(dispatcher, fallbackDialer{}, &wg)
			go func() {
				defer wg.Done()
				err := client.WriteMessageStruct(ssh.SSHAgentcExtension, ssh.SSHAgentExtensionRequest{
					ExtensionType: succeedExtension,
					ExtensionData: []byte("echo"),
				})
				assert.NoErr(t, err)
			}()

			code, resp, err := client.ReadMessage()
			assert.NoErr(t, err)
			assert.Loosely(t, code, should.Equal(ssh.SSHAgentSuccess))
			assert.Loosely(t, resp, should.Match("echo"))
			client.Close()
			wg.Wait()
		})

		t.Run("extension failure response", func(t *testing.T) {
			t.Parallel()
			var wg sync.WaitGroup
			wg.Add(2)
			_, client := newTestAgentAndClient(dispatcher, fallbackDialer{}, &wg)
			go func() {
				defer wg.Done()
				err := client.WriteMessageStruct(ssh.SSHAgentcExtension, ssh.SSHAgentExtensionRequest{
					ExtensionType: failExtension,
					ExtensionData: []byte("echo"),
				})
				assert.NoErr(t, err)
			}()

			code, resp, err := client.ReadMessage()
			assert.NoErr(t, err)
			assert.Loosely(t, code, should.Equal(ssh.SSHAgentExtensionFailure))
			assert.Loosely(t, resp, should.Match(failExtension))
			client.Close()
			wg.Wait()
		})

		t.Run("upstream failure", func(t *testing.T) {
			t.Parallel()
			var wg sync.WaitGroup
			wg.Add(2)
			_, client := newTestAgentAndClient(dispatcher, fallbackDialer{}, &wg)
			go func() {
				defer wg.Done()
				err := client.WriteMessageStruct(ssh.SSHAgentcExtension, ssh.SSHAgentExtensionRequest{
					ExtensionType: otherExtension,
					ExtensionData: []byte("other extension's message"),
				})
				assert.NoErr(t, err)
			}()

			code, resp, err := client.ReadMessage()
			assert.NoErr(t, err)
			assert.Loosely(t, code, should.Equal(ssh.SSHAgentFailure))
			assert.Loosely(t, resp, should.Match([]byte{}))
			client.Close()
			wg.Wait()
		})
	})

	t.Run("Proxy other messages", func(t *testing.T) {
		t.Parallel()
		const testSSHAgentcRequest = 11
		const testSSHAgentResponse = 12

		t.Run("proxy non-extension messages", func(t *testing.T) {
			t.Parallel()
			var wg sync.WaitGroup
			wg.Add(3)

			upstream := newProxyDialer()
			_, client := newTestAgentAndClient(dispatcher, upstream, &wg)
			go func() {
				defer wg.Done()
				err := client.WriteMessage(testSSHAgentcRequest, []byte("upstream"))
				assert.NoErr(t, err)
			}()

			go func() {
				defer wg.Done()
				conn := upstream.getConnection()
				code, payload, err := conn.ReadMessage()
				assert.NoErr(t, err)
				assert.Loosely(t, code, should.Equal(testSSHAgentcRequest))
				assert.Loosely(t, payload, should.Match("upstream"))

				err = conn.WriteMessage(testSSHAgentResponse, []byte("resp"))
				assert.NoErr(t, err)
			}()

			// Read reply from upstream
			code, resp, err := client.ReadMessage()
			assert.NoErr(t, err)
			assert.Loosely(t, code, should.Equal(testSSHAgentResponse))
			assert.Loosely(t, resp, should.Match("resp"))
			client.Close()
			wg.Wait()
		})

		t.Run("proxy extension message not registered to dispatcher", func(t *testing.T) {
			t.Parallel()
			var wg sync.WaitGroup
			wg.Add(3)

			upstream := newProxyDialer()
			_, client := newTestAgentAndClient(dispatcher, upstream, &wg)

			testReq := ssh.SSHAgentExtensionRequest{
				ExtensionType: "test@example.com",
				ExtensionData: []byte("abcd"),
			}

			go func() {
				defer wg.Done()
				err := client.WriteMessageStruct(ssh.SSHAgentcExtension, testReq)
				assert.NoErr(t, err)
			}()

			go func() {
				defer wg.Done()
				conn := upstream.getConnection()
				code, payload, err := conn.ReadMessage()
				assert.NoErr(t, err)
				assert.Loosely(t, code, should.Equal(ssh.SSHAgentcExtension))

				var gotReq ssh.SSHAgentExtensionRequest
				err = ssh.LengthPrefixUnmarshal(payload, &gotReq)
				assert.NoErr(t, err)
				assert.Loosely(t, gotReq, should.Match(testReq))

				err = conn.WriteMessage(ssh.SSHAgentSuccess, []byte("resp"))
				assert.NoErr(t, err)
			}()

			// Read reply from upstream
			code, resp, err := client.ReadMessage()
			assert.NoErr(t, err)
			assert.Loosely(t, code, should.Equal(ssh.SSHAgentSuccess))
			assert.Loosely(t, resp, should.Match("resp"))
			client.Close()
			wg.Wait()
		})
	})
}
