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
	"io"
	"testing"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/ssh"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

// failAgentClientCreator always return an error.
type failAgentClientCreator struct{}

func (_ failAgentClientCreator) Dial(ctx context.Context) (ssh.AgentConn, error) {
	return nil, errors.New("failed to dial")
}

func newFailedAgentDialer() ssh.AgentDialer {
	return failAgentClientCreator{}
}

func createTestRequestPayload(t *testing.T) []byte {
	payload, err := pluginEncode(pluginRequest{
		Type: "sign_helper_request",
		SignData: []pluginSignData{
			{
				AppIDHash:     "appidhash",
				ChallengeHash: "abcdef",
				KeyHandle:     "fedcba",
				Version:       "test_version",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func assertPluginResponse(t *testing.T, out *bytes.Buffer, expected pluginResponse) {
	payload, err := pluginDecode(out.Bytes())
	if err != nil {
		t.Fatal(errors.WrapIf(err, "output can't be decoded as a pluginResponse"))
	}
	assert.Loosely(t, *payload, should.Match(expected))
}

func TestForwardPluginRequest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("failed to dial", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		out := bytes.NewBuffer([]byte{})

		err := ForwardPluginRequest(
			ctx,
			newFailedAgentDialer(),
			bytes.NewReader(createTestRequestPayload(t)),
			out,
		)
		assert.ErrIsLike(t, err, "failed to dial")
		assertPluginResponse(t, out, pluginResponse{
			Type:        "sign_helper_reply",
			Code:        pluginResultCode(pluginError),
			ErrorDetail: "local failure: failed to dial",
		})
	})

	t.Run("bad plugin request length", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		out := bytes.NewBuffer([]byte{})

		err := ForwardPluginRequest(
			ctx,
			ssh.NewProxyDialer(),
			// Not enough bytes for the header.
			bytes.NewReader([]byte{0x00}),
			out,
		)
		assert.ErrIsLike(t, err, "failed to read length prefix: unexpected EOF")
		assertPluginResponse(t, out, pluginResponse{
			Type:        "sign_helper_reply",
			Code:        pluginResultCode(pluginError),
			ErrorDetail: "local failure: failed to read length prefix: unexpected EOF",
		})
	})

	t.Run("bad plugin request payload", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		out := bytes.NewBuffer([]byte{})

		err := ForwardPluginRequest(
			ctx,
			ssh.NewProxyDialer(),
			// Not enough bytes for the payload
			bytes.NewReader([]byte{0xde, 0xca, 0xca, 0xfe, 0x00, 0x00, 0xff}),
			out,
		)
		assert.ErrIsLike(t, err, "failed to read request body: unexpected EOF")
		assertPluginResponse(t, out, pluginResponse{
			Type:        "sign_helper_reply",
			Code:        pluginResultCode(pluginError),
			ErrorDetail: "local failure: failed to read request body: unexpected EOF",
		})
	})

	t.Run("remote agent unexpected socket close", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		out := bytes.NewBuffer([]byte{})

		dialer := ssh.NewProxyDialer()
		go func() {
			c, err := dialer.Accept()
			assert.NoErr(t, err)
			defer c.Close()
		}()

		err := ForwardPluginRequest(
			ctx,
			dialer,
			bytes.NewReader(createTestRequestPayload(t)),
			out,
		)

		assert.ErrIsLike(t, err, "failed to write request: io: read/write on closed pipe")
		assertPluginResponse(t, out, pluginResponse{
			Type:        "sign_helper_reply",
			Code:        pluginResultCode(pluginError),
			ErrorDetail: "ssh agent failure: failed to write request: io: read/write on closed pipe",
		})
	})

	t.Run("remote agent malformed ssh message response", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		out := bytes.NewBuffer([]byte{})

		dialer := ssh.NewProxyDialer()
		go func() {
			c, err := dialer.Accept()
			assert.NoErr(t, err)
			defer c.Close()

			go func() {
				// Consume incoming bytes.
				_, _ = io.ReadAll(c)
			}()

			// Write some junk data.
			c.Write([]byte{0xde, 0xca, 0xca, 0xfe})
		}()

		err := ForwardPluginRequest(
			ctx,
			dialer,
			bytes.NewReader(createTestRequestPayload(t)),
			out,
		)

		assert.ErrIsLike(t, err, "failed to read response: EOF")
		assertPluginResponse(t, out, pluginResponse{
			Type:        "sign_helper_reply",
			Code:        pluginResultCode(pluginError),
			ErrorDetail: "ssh agent failure: failed to read response: EOF",
		})
	})

	t.Run("round trip", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		out := bytes.NewBuffer([]byte{})

		dialer := ssh.NewProxyDialer()
		dispatcher := map[string]ssh.AgentExtensionHandler{
			sshExtensionForwardedChallenge: func(req []byte) ssh.AgentMessage {
				return HandleSSHPluginRequest(ctx, req)
			},
		}

		agent := ssh.NewExtensionAgent(dialer, ssh.NewFallbackDialer(), dispatcher)
		defer agent.Close()
		go agent.ListenLoop(ctx)

		err := ForwardPluginRequest(
			ctx,
			dialer,
			bytes.NewReader(createTestRequestPayload(t)),
			out,
		)

		assert.NoErr(t, err)
		assertPluginResponse(t, out, pluginResponse{
			Type:        "sign_helper_reply",
			Code:        pluginResultCode(pluginError),
			ErrorDetail: "not implemented",
		})
	})

}
