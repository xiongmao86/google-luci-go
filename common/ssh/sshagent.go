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

// Package ssh defines utilities for working with SSH protocols.
package ssh

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"

	"go.chromium.org/luci/common/errors"
)

// SSH Agent Client message codes.
const (
	SSHAgentcExtension = 27
)

// SSH Agent message codes.
const (
	SSHAgentFailure          = 5
	SSHAgentSuccess          = 6
	SSHAgentExtensionFailure = 28
)

// SSHAgentExtensionRequest represents a SSH Agent Extension Request.
type SSHAgentExtensionRequest struct {
	// ExtensionType represents the extension's type.
	ExtensionType string

	// ExtensionData is arbitrary amount of bytes to be passed to the extension.
	ExtensionData []byte
}

// SSHAgentChannel represents a connection between a SSH Agent and its client.
//
// It encodes and decodes SSH Agent messages to/form on-the-wire bytes. See
// https://www.ietf.org/archive/id/draft-miller-ssh-agent-11.html.
type SSHAgentChannel interface {
	// ReadMessage reads and returns the next message, returns message code
	// and payload.
	ReadMessage() (uint8, []byte, error)

	// WriteMessage writes `code` and `bytes` without further encoding.
	WriteMessage(code uint8, bytes []byte) error

	// WriteMessageStruct writes `code` and the length prefix encoded `req`
	// struct.
	//
	// `req` must be a struct that can be marshaled by LengthPrefixMarshal().
	WriteMessageStruct(code uint8, req interface{}) error

	// Close the channel (usually the underlying socket).
	Close()

	// Addr returns the net.Addr of the remote peer.
	Addr() net.Addr
}

// SSHAgentChannel handles on-the-wire SSH Agent protocol format.
type SSHAgentChannelNetConn struct {
	conn net.Conn
}

// ReadMessage reads and returns the next message, returns message code and payload.
func (c SSHAgentChannelNetConn) ReadMessage() (uint8, []byte, error) {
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

// WriteMessage writes `code` and `bytes` without further encoding.
func (c SSHAgentChannelNetConn) WriteMessage(code uint8, bytes []byte) error {
	// Message length is 1 byte of `code` + len bytes of payload.
	msgLen := 1 + len(bytes)

	if err := binary.Write(c.conn, binary.BigEndian, uint32(msgLen)); err != nil {
		return errors.WrapIf(err, "failed to write length prefix")
	}

	if _, err := c.conn.Write([]byte{code}); err != nil {
		return errors.WrapIf(err, "failed to write message code")
	}

	if _, err := c.conn.Write(bytes); err != nil {
		return errors.WrapIf(err, "failed to write payload")
	}

	return nil
}

// WriteMessage writes `code` and the length prefix encoded `req`.
func (c SSHAgentChannelNetConn) WriteMessageStruct(code uint8, req interface{}) error {
	payload, err := LengthPrefixMarshal(req)
	if err != nil {
		return errors.WrapIf(err, "failed to marshal request")
	}

	return c.WriteMessage(code, payload)
}

func (c SSHAgentChannelNetConn) Close() {
	c.conn.Close()
}

func (c SSHAgentChannelNetConn) Addr() net.Addr {
	return c.conn.RemoteAddr()
}

// NewSSHAgentChannel wraps a net.Conn to SSHAgentChannel.
func NewSSHAgentChannel(conn net.Conn) SSHAgentChannel {
	return SSHAgentChannelNetConn{conn}
}

// SSHAgentChannelReplyFailure discards calls to WriteMessage and always read a SSH_AGENT_FAILURE.
type SSHAgentChannelReplyFailure struct{}

// ReadMessage returns a generic SSH Agent Failure.
func (c SSHAgentChannelReplyFailure) ReadMessage() (uint8, []byte, error) {
	return SSHAgentFailure, []byte{}, nil
}

// WriteMessage discards message and returns success.
func (c SSHAgentChannelReplyFailure) WriteMessage(_ uint8, _ []byte) error {
	return nil
}

// WriteMessage discards message and returns success.
func (c SSHAgentChannelReplyFailure) WriteMessageStruct(_ uint8, _ interface{}) error {
	return nil
}

func (_ SSHAgentChannelReplyFailure) Close() {
}

type StubAddr struct{}

func (_ StubAddr) Network() string {
	return "stub"
}

func (_ StubAddr) String() string {
	return "nowhere"
}

func (c SSHAgentChannelReplyFailure) Addr() net.Addr {
	return StubAddr{}
}

// NewSSHAgentAlwaysReplyFailure returns a SSHAgentChannel that discards
// incoming messages, and always produce a SSH_AGENT_FAILURE
// when `ReadMessage` is called.
func NewSSHAgentAlwaysReplyFailure() SSHAgentChannel {
	return SSHAgentChannelReplyFailure{}
}
