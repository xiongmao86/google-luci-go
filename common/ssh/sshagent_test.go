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

package ssh

import (
	"encoding/binary"
	"io"
	"net"
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestSSHAgentChannelReplyFailure(t *testing.T) {
	t.Parallel()

	// Instantiate the channel that always replies with failure.
	ch := NewSSHAgentAlwaysReplyFailure()

	t.Run("ReadMessage returns SSHAgentFailure", func(t *testing.T) {
		t.Parallel()
		code, data, err := ch.ReadMessage()

		// Assert that no error occurred during the read itself.
		assert.NoErr(t, err)
		assert.Loosely(t, code, should.Equal(SSHAgentFailure))
		assert.Loosely(t, data, should.BeEmpty)
	})

	t.Run("WriteMessage is a no-op", func(t *testing.T) {
		t.Parallel()
		err := ch.WriteMessage(SSHAgentcExtension, []byte("some data"))
		assert.NoErr(t, err)
	})

	t.Run("WriteMessageStruct is a no-op", func(t *testing.T) {
		t.Parallel()
		// Define a dummy struct to write.
		req := &SSHAgentExtensionRequest{
			ExtensionType: "test-extension",
			ExtensionData: []byte("some extension data"),
		}
		err := ch.WriteMessageStruct(SSHAgentcExtension, req)
		assert.NoErr(t, err)
	})

	t.Run("Close is a no-op", func(t *testing.T) {
		t.Parallel()
		// Calling Close should not panic or cause any issues.
		// There is no return value to check.
		ch.Close()
	})

	t.Run("Addr returns a valid StubAddr", func(t *testing.T) {
		t.Parallel()
		addr := ch.Addr()

		// Assert that the network and string representations match the stub.
		assert.Loosely(t, addr.Network(), should.Equal("stub"))
		assert.Loosely(t, addr.String(), should.Equal("nowhere"))
	})
}

// TestSSHAgentChannelNetConn covers the implementation of SSHAgentChannelNetConn.
func TestSSHAgentChannelNetConn(t *testing.T) {
	// In memory pipe to test connection.
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() { clientConn.Close() })
	t.Cleanup(func() { serverConn.Close() })

	channel := NewSSHAgentChannel(serverConn)

	t.Run("WriteMessage", func(t *testing.T) {
		payload := []byte("test-payload")
		code := uint8(SSHAgentSuccess)

		// Run the write operation in a goroutine to prevent blocking.
		errCh := make(chan error, 1)
		go func() {
			errCh <- channel.WriteMessage(code, payload)
		}()

		// Read from the other end of the pipe to verify the written data.
		var length uint32
		err := binary.Read(clientConn, binary.BigEndian, &length)
		assert.NoErr(t, err)
		assert.Loosely(t, length, should.Equal(1+len(payload)))

		// Read the full message.
		buf := make([]byte, length)
		_, err = io.ReadFull(clientConn, buf)
		assert.NoErr(t, err)

		// Verify message code and payload.
		assert.Loosely(t, buf[0], should.Equal(code))
		assert.Loosely(t, buf[1:], should.Match(payload))

		// Ensure the write operation completed without error.
		err = <-errCh
		assert.NoErr(t, err)
	})

	t.Run("WriteMessageStruct", func(t *testing.T) {
		// Use a separate pipe for this parallel test.
		client, server := net.Pipe()
		structChannel := NewSSHAgentChannel(server)
		t.Cleanup(func() { client.Close() })
		t.Cleanup(func() { server.Close() })

		req := SSHAgentExtensionRequest{
			ExtensionType: "test-extension@example.com",
			ExtensionData: []byte("some-data"),
		}
		code := uint8(SSHAgentcExtension)

		errCh := make(chan error, 1)
		go func() {
			errCh <- structChannel.WriteMessageStruct(code, req)
		}()

		// Verify the data received on the client side.
		var length uint32
		err := binary.Read(client, binary.BigEndian, &length)
		assert.NoErr(t, err)

		buf := make([]byte, length)
		_, err = io.ReadFull(client, buf)
		assert.NoErr(t, err)

		// Check the message code.
		assert.Loosely(t, buf[0], should.Equal(code))

		// Check that the payload matches our mock marshaling logic.
		expectedPayload, err := LengthPrefixMarshal(req)
		assert.NoErr(t, err)
		assert.Loosely(t, buf[1:], should.Match(expectedPayload))

		// Ensure the write operation was successful.
		err = <-errCh
		assert.NoErr(t, err)
	})

	t.Run("ReadMessage", func(t *testing.T) {
		// Use a separate pipe for this parallel test.
		client, server := net.Pipe()
		readChannel := NewSSHAgentChannel(server)
		t.Cleanup(func() { client.Close() })
		t.Cleanup(func() { server.Close() })

		expectedCode := uint8(SSHAgentFailure)
		expectedPayload := []byte("a failure occurred")
		msgLen := 1 + len(expectedPayload)

		// Write a well-formed message from the client side.
		errCh := make(chan error, 1)
		go func() {
			defer close(errCh)
			buf := make([]byte, 4+msgLen)
			binary.BigEndian.PutUint32(buf, uint32(msgLen))
			buf[4] = expectedCode
			copy(buf[5:], expectedPayload)
			_, err := client.Write(buf)
			errCh <- err
		}()

		// Attempt to read it with the channel.
		code, payload, err := readChannel.ReadMessage()

		// Verify the results.
		assert.NoErr(t, err)
		assert.Loosely(t, code, should.Equal(expectedCode))
		assert.Loosely(t, payload, should.Match(expectedPayload))

		// Check for write errors.
		err = <-errCh
		assert.NoErr(t, err)
	})

	t.Run("ReadMessage handles EOF on length read", func(t *testing.T) {
		_, server := net.Pipe()
		eofChannel := NewSSHAgentChannel(server)
		t.Cleanup(func() { server.Close() })

		// Close the connection immediately to trigger an EOF.
		server.Close()

		_, _, err := eofChannel.ReadMessage()
		assert.ErrIsLike(t, err, "failed to read length")
	})

	t.Run("Close closes the underlying connection", func(t *testing.T) {
		client, server := net.Pipe()
		closeChannel := NewSSHAgentChannel(server)

		closeChannel.Close()

		// After closing, a read on the other end of the pipe should fail.
		buf := make([]byte, 1)
		_, err := client.Read(buf)
		assert.Loosely(t, err, should.Equal(io.EOF))
	})
}
