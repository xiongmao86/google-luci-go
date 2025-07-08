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
	"context"
	"fmt"
	"io"
	"net"
	"sync"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
)

// LuciSSHAgentExtensionHandler defines the function signature of a SSH agent
// extension message handler.
//
// The handler receives a []byte, representing the request payload.
//
// The handler should return (AgentMessageCode, []byte), representsing the response
// message code and payload.
type LuciSSHAgentExtensionHandler func([]byte) (AgentMessageCode, []byte)

// LuciSSHAgentExtensionDispatcher defines a mapping of SSH agent extension
// names to their handler functions.
type LuciSSHAgentExtensionDispatcher map[string]LuciSSHAgentExtensionHandler

// LuciSSHAgentClient forwards requests to a LuciSSHAgent on a remote machine
// via SSH Agent protocol.
type LuciSSHAgentClient struct {
	channel AgentChannel
}

// Send sends `req` to the agent for processing, and returns the response.
func (c *LuciSSHAgentClient) Send(req AgentExtensionRequest) ([]byte, error) {
	if err := c.channel.WriteMessageStruct(AgentcExtension, req); err != nil {
		return nil, errors.WrapIf(err, "failed to write request")
	}

	code, resp, err := c.channel.ReadMessage()
	if err != nil {
		return nil, errors.WrapIf(err, "failed to read response")
	}

	switch code {
	case AgentSuccess:
		return resp, nil
	case AgentFailure:
		return nil, fmt.Errorf("extension request failed (SSH_AGENT_FAILURE), response: %v", resp)
	case AgentExtensionFailure:
		// Agent understood the extension, but failed to handle it.
		return nil, fmt.Errorf("extension request failed (SSH_AGENT_EXTENSION_FAILURE): %s", string(resp))
	default:
		return nil, fmt.Errorf("agent's response code doesn't make sense: %v, response body: %v", code, resp)
	}
}

func NewLuciSSHAgentClient(c AgentChannel) *LuciSSHAgentClient {
	return &LuciSSHAgentClient{c}
}

type upstreamDialer interface {
	Dial(context.Context) AgentChannel
}

type LuciSSHAgent struct {
	upstreamDialer upstreamDialer
	listener       net.Listener
	dispatcher     LuciSSHAgentExtensionDispatcher
	wg             sync.WaitGroup
}

// Close closes the listener and all client connections.
func (a *LuciSSHAgent) Close() {
	a.listener.Close()
	a.wg.Wait()
}

// ConnectString returns a string that can be passed as SSH_AUTH_SOCK to
// a child process (e.g. ssh) to use this LuciSSHAgent.
func (a *LuciSSHAgent) ConnectString() string {
	return a.listener.Addr().String()
}

type upstreamWithFallback struct {
	// Upstream SSH_AUTH_SOCK.
	upstream string
}

// Dial connects to an upstream SSH_AUTH_SOCK. On failure, it returns a fallback channel.
func (u upstreamWithFallback) Dial(ctx context.Context) AgentChannel {
	if u.upstream == "" {
		logging.Warningf(ctx, "No upstream SSH_AUTH_SOCK.")
		logging.Warningf(ctx, "Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return NewFallbackAgent()
	}

	upConn, err := net.Dial("unix", u.upstream)
	if err != nil {
		logging.Warningf(ctx, "Failed to dial upstream SSH_AUTH_SOCK, %v", err)
		logging.Warningf(ctx, "Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return NewFallbackAgent()
	}

	logging.Infof(ctx, "Upstream socket dialed: %v", upConn.RemoteAddr())
	return NewAgentChannel(upConn)
}

// Message loop for handling a new client connection.
func (a *LuciSSHAgent) handleClient(ctx context.Context, conn net.Conn) {
	a.wg.Add(1)
	defer a.wg.Done()

	client := NewAgentChannel(conn)
	defer client.Close()

	upstream := a.upstreamDialer.Dial(ctx)
	defer upstream.Close()

	go func() {
		<-ctx.Done()
		client.Close()
		upstream.Close()
	}()

	for {
		msgCode, payload, err := client.ReadMessage()
		if err != nil {
			if errors.Is(err, io.EOF) {
				logging.Infof(ctx, "Client socket closed: %v:%v", client.Addr().Network(), client.Addr().String())
			} else {
				logging.Warningf(ctx, "Failed to read SSH Agent client message: %v, socket: %v", err, conn)
			}
			return
		}
		logging.Infof(ctx, "Read client message code %d, payload length: %d", msgCode, len(payload))

		// Handle SSH agent extension requests registered in `extensionDispatcher`.
		if msgCode == AgentcExtension {
			var req AgentExtensionRequest
			if err := LengthPrefixUnmarshal(payload, &req); err != nil {
				logging.Warningf(ctx, "Failed to unmarshal SSH Agent extension request: %v", err)
				return
			}

			logging.Infof(ctx, "Received SSH Agent extension: %v, payload len: %v", req.ExtensionType, len(req.ExtensionData))
			if handler, ok := a.dispatcher[req.ExtensionType]; ok {
				logging.Infof(ctx, "Dispatching LUCI SSH extension: %s", req.ExtensionType)
				code, payload := handler(req.ExtensionData)
				client.WriteMessage(code, payload)
				continue
			}
		}

		// If our agent didn't handle the request, proxy it to upstream.
		logging.Infof(ctx, "Forwarding SSH agent message %d to upstream", msgCode)
		if err := upstream.WriteMessage(msgCode, payload); err != nil {
			logging.Warningf(ctx, "Failed to write message to upstream socket: %v", err)
			return
		}
		msgCode, resp, err := upstream.ReadMessage()
		if err != nil {
			logging.Warningf(ctx, "Failed to read message from upstream socket: %v", err)
			return
		}
		if err := client.WriteMessage(msgCode, resp); err != nil {
			logging.Warningf(ctx, "Failed to write message to client: %v", err)
			return
		}
	}
}

// ListenLoop causes LuciSSHAgent to start accepting client connections.
//
// It should be called in a goroutine to handle requests.
func (a *LuciSSHAgent) ListenLoop(ctx context.Context) {
	clientCtx, cancelFunc := context.WithCancel(ctx)
	defer cancelFunc()

	for {
		conn, err := a.listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				logging.Infof(ctx, "Socket listener closed.")
			} else {
				logging.Warningf(ctx, "Failed to accept connection: %v", err)
			}
			return
		}

		// Spawn a goroutine to handle each client.
		go a.handleClient(clientCtx, conn)
	}
}
