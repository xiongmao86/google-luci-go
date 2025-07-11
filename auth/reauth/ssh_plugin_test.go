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
	"context"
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

// func createTestPluginRequest(t *testing.T) []byte {
// 	payload, err := pluginEncode(
// 		webauthn.GetAssertionRequest{
// 			Type:   "get",
// 			Origin: "example.com",
// 			RequestData: webauthn.GetAssertionRequestData{
// 				RPID:          "rpid",
// 				Challenge:     "abcd",
// 				TimeoutMillis: 10000,
// 			},
// 		})
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	return payload
// }

// func assertPluginResponseIsErrorLike(t *testing.T, out *bytes.Buffer, expectedError string) {
// 	var resp webauthn.GetAssertionResponse
// 	if err := pluginDecode(out.Bytes(), &resp); err != nil {
// 		t.Fatal(errors.WrapIf(err, "output can't be decoded as a pluginResponse"))
// 	}
// 	assert.Loosely(t, resp.Type, should.Equal("getResponse"))
// 	assert.Loosely(t, resp.Error, should.Match(expectedError))
// }

func TestSendSSHAgentExtensionRequest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("failed to dial", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		_, err := sendSSHAgentExtensionRequest(
			ctx,
			newFailedAgentDialer(),
			[]byte{0x00, 0x01},
		)
		assert.ErrIsLike(t, err, "local failure: failed to dial")
	})

	t.Run("agent failure", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		dialer := ssh.NewProxyDialer()
		go func() {
			c, err := dialer.Accept()
			assert.NoErr(t, err)
			defer c.Close()

			// Close the connection without writing a response.
		}()

		_, err := sendSSHAgentExtensionRequest(
			ctx,
			dialer,
			[]byte{0x00, 0x01},
		)
		assert.ErrIsLike(t, err, "ssh agent failure: ")
	})

	t.Run("agent succeed", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		dialer := ssh.NewProxyDialer()
		requestPayload := []byte{0x00, 0x01}

		go func() {
			c, err := dialer.Accept()
			assert.NoErr(t, err)

			conn := ssh.NewAgentConn(c)
			defer conn.Close()

			go func() {
				msg, err := conn.Read()
				assert.NoErr(t, err)
				assert.Loosely(t, msg.Code, should.Equal(ssh.AgentcExtension))
				var req ssh.AgentExtensionRequest
				ssh.UnmarshalBody(msg.Payload, &req)
				assert.NoErr(t, err)
				assert.That(t, req.ExtensionType, should.Equal(sshExtensionForwardedChallenge))
				assert.That(t, req.ExtensionData, should.Match(requestPayload))
			}()
			conn.Write(ssh.AgentMessage{
				Code:    ssh.AgentSuccess,
				Payload: []byte("ok"),
			})
			conn.Close()
		}()

		resp, err := sendSSHAgentExtensionRequest(
			ctx,
			dialer,
			requestPayload,
		)
		assert.NoErr(t, err)
		assert.That(t, resp, should.Match([]byte("ok")))
	})

	// t.Run("bad plugin request length", func(t *testing.T) {
	// 	t.Parallel()
	// 	ctx, cancel := context.WithCancel(ctx)
	// 	defer cancel()
	// 	out := bytes.NewBuffer([]byte{})

	// 	_, err := sendSSHAgentExteionRequest(
	// 		ctx,
	// 		ssh.NewProxyDialer(),
	// 		[]byte{0x00, 0x01},
	// 	)
	// 	assert.ErrIsLike(t, err, "failed to read length prefix: unexpected EOF")
	// 	assertPluginResponseIsErrorLike(t, out, "local failure: failed to read length prefix: unexpected EOF")
	// })

	// t.Run("bad plugin request payload", func(t *testing.T) {
	// 	t.Parallel()
	// 	ctx, cancel := context.WithCancel(ctx)
	// 	defer cancel()
	// 	out := bytes.NewBuffer([]byte{})

	// 	err := ForwardPluginRequest(
	// 		ctx,
	// 		ssh.NewProxyDialer(),
	// 		// Not enough bytes for the payload
	// 		bytes.NewReader([]byte{0xde, 0xca, 0xca, 0xfe, 0x00, 0x00, 0xff}),
	// 		out,
	// 	)
	// 	assert.ErrIsLike(t, err, "failed to read request body: unexpected EOF")
	// 	assertPluginResponseIsErrorLike(t, out, "local failure: failed to read request body: unexpected EOF")
	// })

	// t.Run("remote agent unexpected socket close", func(t *testing.T) {
	// 	t.Parallel()
	// 	ctx, cancel := context.WithCancel(ctx)
	// 	defer cancel()
	// 	out := bytes.NewBuffer([]byte{})

	// 	dialer := ssh.NewProxyDialer()
	// 	go func() {
	// 		c, err := dialer.Accept()
	// 		assert.NoErr(t, err)
	// 		defer c.Close()
	// 	}()

	// 	err := ForwardPluginRequest(
	// 		ctx,
	// 		dialer,
	// 		bytes.NewReader(createTestRequestPayload(t)),
	// 		out,
	// 	)

	// 	assert.ErrIsLike(t, err, "failed to write request: io: read/write on closed pipe")
	// 	assertPluginResponseIsErrorLike(t, out, "ssh agent failure: failed to write request: io: read/write on closed pipe")
	// })

	// t.Run("remote agent malformed ssh message response", func(t *testing.T) {
	// 	t.Parallel()
	// 	ctx, cancel := context.WithCancel(ctx)
	// 	defer cancel()
	// 	out := bytes.NewBuffer([]byte{})

	// 	dialer := ssh.NewProxyDialer()
	// 	go func() {
	// 		c, err := dialer.Accept()
	// 		assert.NoErr(t, err)
	// 		defer c.Close()

	// 		go func() {
	// 			// Consume incoming bytes.
	// 			_, _ = io.ReadAll(c)
	// 		}()

	// 		// Write some junk data.
	// 		c.Write([]byte{0x00, 0x00, 0xca, 0xfe})
	// 	}()

	// 	err := ForwardPluginRequest(
	// 		ctx,
	// 		dialer,
	// 		bytes.NewReader(createTestRequestPayload(t)),
	// 		out,
	// 	)

	// 	assert.ErrIsLike(t, err, "failed to read response: EOF")
	// 	assertPluginResponseIsErrorLike(t, out, "ssh agent failure: failed to read response: EOF")
	// })
}
