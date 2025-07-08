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
	"net"

	"go.chromium.org/luci/common/errors"
)

// AgentMessageCode is a SSH agent message code.
type AgentMessageCode uint8

// SSH Agent Client message codes.
const (
	AgentcExtension AgentMessageCode = 27
)

// SSH Agent message codes.
const (
	AgentFailure          AgentMessageCode = 5
	AgentSuccess          AgentMessageCode = 6
	AgentExtensionFailure AgentMessageCode = 28
)

// AgentExtensionRequest represents a SSH Agent Extension Request.
type AgentExtensionRequest struct {
	// ExtensionType represents the extension's type.
	ExtensionType string

	// ExtensionData is arbitrary amount of bytes to be passed to the extension.
	ExtensionData []byte
}

// AgentChannel represents a connection between a SSH Agent and its client.
//
// It encodes and decodes SSH Agent messages to/from on-the-wire bytes. See
// https://www.ietf.org/archive/id/draft-miller-ssh-agent-11.html.
type AgentChannel interface {
	// ReadMessage reads and returns the next message, returns message code
	// and payload.
	ReadMessage() (AgentMessageCode, []byte, error)

	// WriteMessage writes `code` and `bytes` without further encoding.
	WriteMessage(code AgentMessageCode, bytes []byte) error

	// WriteMessageStruct writes `code` and the length prefix encoded `req`
	// struct.
	//
	// `req` must be a struct that can be marshaled by LengthPrefixMarshal().
	WriteMessageStruct(code AgentMessageCode, req interface{}) error

	// Close the channel (usually the underlying socket).
	Close()

	// Addr returns the net.Addr of the remote peer.
	Addr() net.Addr
}

// AgentChannelNetConn handles on-the-wire SSH Agent protocol format.
type AgentChannelNetConn struct {
	conn net.Conn
}

// ReadMessage reads and returns the next message, returns message code and payload.
func (c AgentChannelNetConn) ReadMessage() (AgentMessageCode, []byte, error) {
	msg, err := readLengthPrefixBytes(c.conn)
	if err != nil {
		return 0, nil, errors.WrapIf(err, "failed to read ssh agent message")
	}

	// First byte is message code, followed by response body.
	return AgentMessageCode(msg[0]), msg[1:], nil
}

// WriteMessage writes `code` and `bytes` without further encoding.
func (c AgentChannelNetConn) WriteMessage(code AgentMessageCode, bytes []byte) error {
	// Message length is 1 byte of `code` + len bytes of payload.
	msgLen := 1 + len(bytes)

	msg := make([]byte, msgLen)
	msg[0] = byte(code)
	copy(msg[1:], bytes)

	if err := writeLengthPrefixBytes(c.conn, msg); err != nil {
		return errors.WrapIf(err, "failed to write agent message")
	}

	return nil
}

// WriteMessage writes `code` and the length prefix encoded `req`.
func (c AgentChannelNetConn) WriteMessageStruct(code AgentMessageCode, req interface{}) error {
	payload, err := LengthPrefixMarshal(req)
	if err != nil {
		return errors.WrapIf(err, "failed to marshal request")
	}

	return c.WriteMessage(code, payload)
}

func (c AgentChannelNetConn) Close() {
	c.conn.Close()
}

func (c AgentChannelNetConn) Addr() net.Addr {
	return c.conn.RemoteAddr()
}

// NewAgentChannel wraps a net.Conn to AgentChannel.
func NewAgentChannel(conn net.Conn) AgentChannel {
	return AgentChannelNetConn{conn}
}
