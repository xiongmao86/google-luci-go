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
	"fmt"
	"io"
	"log"
	"net"
	"slices"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/ssh"
)

// LuciSSHAgentExtensionHandler defines the function signature of a SSH agent
// extension message handler.
//
// The handler receives a []byte, representing the request payload.
//
// The handler should return (uint8, []byte), representsing the response
// message code and payload.
type LuciSSHAgentExtensionHandler func([]byte) (uint8, []byte)

// LuciSSHAgentExtensionDispatcher defines a mapping of SSH agent extension
// names to their handler functions.
type LuciSSHAgentExtensionDispatcher map[string]LuciSSHAgentExtensionHandler

// LuciSSHAgentClient forwards requests to a LuciSSHAgent on a remote machine
// via SSH Agent protocol.
type LuciSSHAgentClient struct {
	channel ssh.SSHAgentChannel
}

// Send sends `req` to the agent for processing, and returns the response.
func (c *LuciSSHAgentClient) Send(req ssh.SSHAgentExtensionRequest) ([]byte, error) {
	if err := c.channel.WriteMessageStruct(ssh.SSHAgentcExtension, req); err != nil {
		return nil, errors.WrapIf(err, "failed to write request")
	}

	code, resp, err := c.channel.ReadMessage()
	if err != nil {
		return nil, errors.WrapIf(err, "failed to read response")
	}

	switch code {
	case ssh.SSHAgentSuccess:
		return resp, nil
	case ssh.SSHAgentFailure:
		return nil, fmt.Errorf("extension request failed (SSH_AGENT_FAILURE), response: %v", resp)
	case ssh.SSHAgentExtensionFailure:
		// Agent understood the extension, but failed to handle it.
		return nil, fmt.Errorf("extension request failed (SSH_AGENT_EXTENSION_FAILURE): %s", string(resp))
	default:
		return nil, fmt.Errorf("agent's response code doesn't make sense: %v, response body: %v", code, resp)
	}
}

func NewLuciSSHAgentClient(c ssh.SSHAgentChannel) *LuciSSHAgentClient {
	return &LuciSSHAgentClient{c}
}

type upstreamDialer interface {
	Dial() ssh.SSHAgentChannel
}

type LuciSSHAgent struct {
	upstreamDialer upstreamDialer
	listener       net.Listener
	dispatcher     LuciSSHAgentExtensionDispatcher
	cleanupFns     []func()
	log            *log.Logger
}

func (a LuciSSHAgent) Close() {
	for _, fn := range slices.Backward(a.cleanupFns) {
		fn()
	}
}

// ConnectString returns a string that can be passed as SSH_AUTH_SOCK to
// a child process (e.g. ssh) to use this LuciSSHAgent.
func (a LuciSSHAgent) ConnectString() string {
	return a.listener.Addr().String()
}

type upstreamWithFallback struct {
	// Upstream SSH_AUTH_SOCK.
	upstream string
	log      *log.Logger
}

// Dial connects to an upstream SSH_AUTH_SOCK. On failure, it returns a fallback channel.
func (u upstreamWithFallback) Dial() ssh.SSHAgentChannel {
	if u.upstream == "" {
		u.log.Printf("No upstream SSH_AUTH_SOCK.")
		u.log.Printf("Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return ssh.NewSSHAgentAlwaysReplyFailure()
	}

	upConn, err := net.Dial("unix", u.upstream)
	if err != nil {
		u.log.Printf("Failed to dial upstream SSH_AUTH_SOCK, %v", err)
		u.log.Printf("Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return ssh.NewSSHAgentAlwaysReplyFailure()
	}

	u.log.Printf("Upstream socket dialed: %v", upConn.RemoteAddr())
	return ssh.NewSSHAgentChannel(upConn)
}

// Message loop for handling a new client connection.
func (a LuciSSHAgent) handleClient(conn net.Conn) {
	channel := ssh.NewSSHAgentChannel(conn)
	defer channel.Close()

	upChannel := a.upstreamDialer.Dial()
	defer upChannel.Close()

	for {
		msgCode, payload, err := channel.ReadMessage()
		if err != nil {
			if errors.Is(err, io.EOF) {
				a.log.Printf("Client socket closed: %v:%v", channel.Addr().Network(), channel.Addr().String())
			} else {
				a.log.Printf("Failed to read SSH Agent client message: %v, socket: %v", err, conn)
			}
			return
		}
		a.log.Printf("Read client message code %d, payload length: %d", msgCode, len(payload))

		// Handle SSH agent extension requests registered in `extensionDispatcher`.
		if msgCode == ssh.SSHAgentcExtension {
			var req ssh.SSHAgentExtensionRequest
			if err := ssh.LengthPrefixUnmarshal(payload, &req); err != nil {
				a.log.Printf("Failed to unmarshal SSH Agent extension request: %v", err)
				return
			}

			a.log.Printf("Received SSH Agent extension: %v, payload len: %v", req.ExtensionType, len(req.ExtensionData))
			if handler, ok := a.dispatcher[req.ExtensionType]; ok {
				a.log.Printf("Dispatching LUCI SSH extension: %s", req.ExtensionType)
				code, payload := handler(req.ExtensionData)
				channel.WriteMessage(code, payload)
				continue
			}
		}

		// If our agent didn't handle the request, proxy it to upstream.
		a.log.Printf("Forwarding SSH agent message %d to upstream", msgCode)
		if err := upChannel.WriteMessage(msgCode, payload); err != nil {
			a.log.Printf("Failed to write message to upstream socket: %v", err)
			return
		}
		msgCode, resp, err := upChannel.ReadMessage()
		if err != nil {
			a.log.Printf("Failed to read message from upstream socket: %v", err)
			return
		}
		if err := channel.WriteMessage(msgCode, resp); err != nil {
			a.log.Printf("Failed to write message to client: %v", err)
			return
		}
	}
}

// ListenLoop causes LuciSSHAgent to start accepting client connections.
//
// It should be called in a goroutine to handle requests.
func (a LuciSSHAgent) ListenLoop() {
	for {
		conn, err := a.listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				a.log.Printf("Socket listener closed.")
			} else {
				a.log.Printf("Failed to accept connection: %v", err)
			}
			return
		}

		// Spawn a goroutine to handle each client.
		go a.handleClient(conn)
	}
}
