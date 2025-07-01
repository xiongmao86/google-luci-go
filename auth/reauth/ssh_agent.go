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
	"encoding/binary"
	"fmt"
	"io"
	"net"

	"go.chromium.org/luci/common/errors"
)

// SSH Agent Client message codes.
const (
	SshAgentcExtension = 27
)

// SSH Agent message codes.
const (
	SshAgentFailure          = 5
	SshAgentSuccess          = 6
	SshAgentExtensionFailure = 28
)

// SshAgentExtensionRequest represents a SSH Agent Extension Request.
type SshAgentExtensionRequest struct {
	// ExtensionType represents the extension's type.
	ExtensionType string

	// ExtensionData is arbitrary amount of bytes to be passed to the extension.
	ExtensionData []byte
}

// SshAgentExtensionResponse represents a SSH Agent Extension Response.
type SshAgentExtensionResponse struct {
	ExtensionData []byte
}

type SshAgentChannel interface {
	// ReadMessage reads and returns the next message, returns message code and payload.
	ReadMessage() (uint8, []byte, error)

	// WriteMessage writes `code` and the length prefix encoded `req`.
	//
	// `req` can be a []byte, or struct that can be marshaled by lengthprefix.LengthPrefixMarshal.
	WriteMessage(code uint8, req interface{}) error

	// Close the channel (usually the underlying socket).
	Close()

	// Addr returns the net.Addr of the remote peer.
	Addr() net.Addr
}

// SshAgentChannel handles on-the-wire SSH Agent protocol format.
type SshAgentChannelNetConn struct {
	conn net.Conn
}

// ReadMessage reads and returns the next message, returns message code and payload.
func (c SshAgentChannelNetConn) ReadMessage() (uint8, []byte, error) {
	var msgLen uint32
	if err := binary.Read(c.conn, binary.BigEndian, &msgLen); err != nil {
		return 0, nil, fmt.Errorf("failed to read length: %w", err)
	}

	// Read response.
	msg := make([]byte, msgLen)
	if _, err := io.ReadFull(c.conn, msg); err != nil {
		return 0, nil, errors.WrapIf(err, "falied to read response payload")
	}

	// First byte is message code, followed by response body.
	return msg[0], msg[1:], nil
}

// WriteMessage writes `code` and the length prefix encoded `req`.
func (c SshAgentChannelNetConn) WriteMessage(code uint8, req interface{}) error {
	payload, err := LengthPrefixMarshal(req)
	if err != nil {
		return errors.WrapIf(err, "failed to marshal request")
	}

	// Message length is 1 byte of `code` + len bytes of payload.
	msgLen := 1 + len(payload)

	if err := binary.Write(c.conn, binary.BigEndian, uint32(msgLen)); err != nil {
		return errors.WrapIf(err, "failed to write length prefix")
	}

	if _, err := c.conn.Write([]byte{code}); err != nil {
		return errors.WrapIf(err, "failed to write message code")
	}

	if _, err := c.conn.Write(payload); err != nil {
		return errors.WrapIf(err, "failed to write payload")
	}

	return nil
}

func (c SshAgentChannelNetConn) Close() {
	c.conn.Close()
}

func (c SshAgentChannelNetConn) Addr() net.Addr {
	return c.conn.RemoteAddr()
}

// NewSshAgentChannel wraps a net.Conn to SshAgentChannel.
func NewSshAgentChannel(conn net.Conn) SshAgentChannel {
	return SshAgentChannelNetConn{conn}
}

// SshAgentChannelReplyFailure discards calls to WriteMessage and always read a SSH_AGENT_FAILURE.
type SshAgentChannelReplyFailure struct{}

// ReadMessage returns a generic SSH Agent Failure.
func (c SshAgentChannelReplyFailure) ReadMessage() (uint8, []byte, error) {
	return SshAgentFailure, []byte{}, nil
}

// WriteMessage discards message and returns success.
func (c SshAgentChannelReplyFailure) WriteMessage(_ uint8, _ interface{}) error {
	return nil
}

func (_ SshAgentChannelReplyFailure) Close() {
}

type StubAddr struct{}

func (_ StubAddr) Network() string {
	return "stub"
}

func (_ StubAddr) String() string {
	return "nowhere"
}

func (c SshAgentChannelReplyFailure) Addr() net.Addr {
	return StubAddr{}
}

// NewSshAgentAlwaysReplyFailure returns a SshAgentChannel that discards
// incoming messages, and always produce a SSH_AGENT_FAILURE
// when `ReadMessage` is called.
func NewSshAgentAlwaysReplyFailure() SshAgentChannel {
	return SshAgentChannelReplyFailure{}
}
