// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package reauth

import (
	"bytes"
	"context"
	"testing"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/ssh"
	"go.chromium.org/luci/common/ssh/testutil"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/common/webauthn"
)

func createTestPluginRequest(t *testing.T) []byte {
	payload, err := pluginEncode(
		webauthn.GetAssertionRequest{
			Type:   "get",
			Origin: "example.com",
			RequestData: webauthn.GetAssertionRequestData{
				RPID:          "rpid",
				Challenge:     "abcd",
				TimeoutMillis: 10000,
			},
		})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func assertPluginResponseIsErrorLike(t *testing.T, out bytes.Buffer, expectedErrorSubstring string) {
	var resp webauthn.GetAssertionResponse
	if err := pluginDecode(out.Bytes(), &resp); err != nil {
		t.Fatal(errors.WrapIf(err, "output can't be decoded as a pluginResponse"))
	}
	assert.Loosely(t, resp.Type, should.Equal("getResponse"))
	assert.Loosely(t, resp.Error, should.ContainSubstring(expectedErrorSubstring))
}

// TODO: move this to testutil.
// failureDialer always fail to Dial()
type failureDialer struct{}

func (_ failureDialer) Dial(ctx context.Context) (ssh.AgentConn, error) {
	return nil, errors.New("failed to dial")
}

func TestSSHPluginMain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("bad input message", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		var out bytes.Buffer
		err := SSHPluginMain(
			ctx,
			failureDialer{},
			// Incomplete plugin header.
			bytes.NewReader([]byte{0xff, 0x00}),
			&out,
		)

		assert.ErrIsLike(t, err, "failed to read plugin frame header")
		assertPluginResponseIsErrorLike(t, out, "ssh plugin local failure: pluginRead: failed to read plugin frame header: unexpected EOF")
	})

	t.Run("failed to dial", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		var out bytes.Buffer
		err := SSHPluginMain(
			ctx,
			failureDialer{},
			bytes.NewReader(createTestPluginRequest(t)),
			&out,
		)
		assert.ErrIsLike(t, err, "failed to dial")
		assertPluginResponseIsErrorLike(t, out, "ssh plugin local failure: failed to dial")
	})

	t.Run("agent connection closed", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		dialer := testutil.NewTestAgentDialer(func(c ssh.AgentConn) {
			c.Close()
		})
		defer dialer.Cleanup()

		var out bytes.Buffer
		err := SSHPluginMain(
			ctx,
			dialer,
			bytes.NewReader(createTestPluginRequest(t)),
			&out,
		)
		assert.ErrIsLike(t, err, "failed to write request: ")
		assertPluginResponseIsErrorLike(t, out, "ssh plugin upstream failure: failed to write request:")
	})

	t.Run("generic agent failure", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		dialer := testutil.NewTestAgentDialer(func(c ssh.AgentConn) {
			_, err := c.Read()
			defer c.Close()
			assert.NoErr(t, err)
			c.Write(ssh.AgentMessage{Code: ssh.AgentFailure})
		})
		defer dialer.Cleanup()

		var out bytes.Buffer
		err := SSHPluginMain(
			ctx,
			dialer,
			bytes.NewReader(createTestPluginRequest(t)),
			&out,
		)
		assert.ErrIsLike(t, err, "extension request failed (SSH_AGENT_FAILURE)")
		assertPluginResponseIsErrorLike(t, out, "ssh plugin upstream failure: extension request failed (SSH_AGENT_FAILURE)")
	})

	t.Run("agent succeed", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		pluginRequest := []byte{0xca, 0xfe}
		pluginResponse := []byte{0xde, 0xca, 0xfe}

		dialer := testutil.NewTestAgentDialer(func(c ssh.AgentConn) {
			msg, err := c.Read()
			defer c.Close()

			assert.NoErr(t, err)
			assert.That(t, msg.Code, should.Equal(ssh.AgentcExtension))

			// Check payload is correct.
			var extReq ssh.AgentExtensionRequest
			err = ssh.UnmarshalBody(msg.Payload, &extReq)
			assert.NoErr(t, err)
			assert.That(t, extReq.ExtensionType, should.Equal(sshExtensionForwardedChallenge))
			assert.That(t, extReq.ExtensionData, should.Match(pluginRequest))

			// Write response.
			c.Write(ssh.AgentMessage{Code: ssh.AgentSuccess, Payload: pluginResponse})
		})
		defer dialer.Cleanup()

		var pluginStdin bytes.Buffer
		err := pluginWriteFrame(&pluginStdin, pluginRequest)
		assert.NoErr(t, err)

		var pluginStdout bytes.Buffer
		err = SSHPluginMain(
			ctx,
			dialer,
			&pluginStdin,
			&pluginStdout,
		)
		assert.NoErr(t, err)

		gotResponse, err := pluginReadFrame(&pluginStdout)
		assert.NoErr(t, err)
		assert.That(t, gotResponse, should.Match(pluginResponse))
	})
}
