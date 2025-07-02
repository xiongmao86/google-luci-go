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
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"slices"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/ssh"
)

// SSH agent extension names. They serves as request identifiers and need to remain backward
// compatible.
const (
	// Perform a U2F plugin request.
	luciSSHAgentExtensionU2FPluginRequest = "u2f-plugin-request@luci-ssh-agent.reauth.chromium.org"
)

// LuciSSHAgentClient forwards requests to a LuciSSHAgent on a remote machine
// via SSH Agent protocol.
type LuciSSHAgentClient struct {
	channel ssh.SSHAgentChannel
}

// Forward a U2F plugin request and retrieve its response.
func (c *LuciSSHAgentClient) SendPluginU2FChallenge(req []byte) ([]byte, error) {
	resp, err := c.send(ssh.SSHAgentExtensionRequest{
		ExtensionType: luciSSHAgentExtensionU2FPluginRequest,
		ExtensionData: req,
	})

	if err != nil {
		return nil, err
	}

	return resp, nil
}

// Send sends `req` to the agent for processing, and returns the response.
func (c *LuciSSHAgentClient) send(req ssh.SSHAgentExtensionRequest) ([]byte, error) {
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

type LuciSSHAgent struct {
	// Upstream SSH_AUTH_SOCK.
	upstream string

	listener net.Listener

	cleanupFns []func()
}

func (a LuciSSHAgent) Close() {
	for _, fn := range slices.Backward(a.cleanupFns) {
		fn()
	}
}

// Creates a New LuciSSHAgent that serves on a Unix Domain Socket.
func NewUnixSocketAgent(upstreamSSHAgent string) (*LuciSSHAgent, error) {
	var cleanupFns []func()

	// Create a UNIX socket.
	tempFile, err := os.CreateTemp("", "luci_ssh_agent.")
	if err != nil {
		log.Fatalf("Failed to create temporary file for socket: %v", err)
	}
	tempSocketPath := tempFile.Name()
	tempFile.Close()
	os.Remove(tempSocketPath)

	listener, err := net.Listen("unix", tempSocketPath)
	if err != nil {
		log.Fatalf("Failed to listen on new socket: %v", err)
	}
	cleanupFns = append(cleanupFns,
		func() { os.Remove(tempSocketPath) },
		func() { listener.Close() },
	)
	log.Printf("Server listens on: %v", listener.Addr())

	agent := &LuciSSHAgent{
		upstream:   upstreamSSHAgent,
		listener:   listener,
		cleanupFns: cleanupFns,
	}

	return agent, nil
}

// ConnectString returns a string that can be passed as SSH_AUTH_SOCK to
// a child process (e.g. ssh) to use this LuciSSHAgent.
func (a LuciSSHAgent) ConnectString() string {
	return a.listener.Addr().String()
}

// Dial the `upstream` SSH_AUTH_SOCK, if it fails for any reason, use the fallback
// "always respond with SSH agent failure" channel.
func ensureUpstreamSSHAuthSockWithFallback(upstream string) ssh.SSHAgentChannel {
	if upstream == "" {
		log.Printf("No upstream SSH_AUTH_SOCK.")
		log.Printf("Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return ssh.NewSSHAgentAlwaysReplyFailure()
	}

	upConn, err := net.Dial("unix", upstream)
	if err != nil {
		log.Printf("Failed to dial upstream SSH_AUTH_SOCK, %v", err)
		log.Printf("Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return ssh.NewSSHAgentAlwaysReplyFailure()
	}

	log.Printf("Upstream socket dialed: %v", upConn.RemoteAddr())
	return ssh.NewSSHAgentChannel(upConn)
}

func newU2FPluginErrorResponse(err error) (uint8, []byte) {
	resp, err := json.Marshal(pluginResponse{
		Type:        "sign_helper_reply",
		Code:        unknownError,
		ErrorDetail: err.Error(),
	})
	if err != nil {
		return ssh.SSHAgentExtensionFailure, []byte{}
	}
	return ssh.SSHAgentExtensionFailure, resp
}

func handleU2FPluginRequest(payload []byte) (responseCode uint8, responsePayload []byte) {
	log.Printf("Handling U2F Plugin Request.")

	h := newCustomSKHandler(reAuthOrigin)
	if !h.IsAvailable() {
		return newU2FPluginErrorResponse(fmt.Errorf("SK signing plugin isn't configured."))
	}

	c := context.Background()
	var req pluginRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		return newU2FPluginErrorResponse(errors.WrapIf(err, "failed to unmarshal plugin request"))
	}

	resp, err := h.AuthWithPlugin(c, &req)
	if err != nil {
		return newU2FPluginErrorResponse(errors.WrapIf(err, "failed to complete plugin request"))
	}

	paylod, err := json.Marshal(resp)
	if err != nil {
		return newU2FPluginErrorResponse(errors.WrapIf(err, "failed to marshal plugin response"))
	}

	return ssh.SSHAgentSuccess, paylod
}

// SSH agent extension handler signature.
//
// The handler receives a []byte, representing the request payload.
//
// The handler should return (uint8, []byte), representsing the response
// message code and payload.
type sshAgentExtensionHandler func([]byte) (uint8, []byte)

// Mapping from SSH agent extension name to their handler functions.
var extensionDispatcher = map[string]sshAgentExtensionHandler{
	luciSSHAgentExtensionU2FPluginRequest: handleU2FPluginRequest,
}

// Message loop for client connection. Should be called in a goroutine.
//
// `upstream` is the upstream SSH_AUTH_SOCK address, or "" if there's
// no upstream.
func handleClient(conn net.Conn, upstream string) {
	channel := ssh.NewSSHAgentChannel(conn)
	defer channel.Close()

	upChannel := ensureUpstreamSSHAuthSockWithFallback(upstream)
	defer upChannel.Close()

	for {
		// Indicate if the message should be forwarded to upstream socket.
		msgCode, payload, err := channel.ReadMessage()
		if err != nil {
			if errors.Is(err, io.EOF) {
				log.Printf("Client socket closed: %v:%v", channel.Addr().Network(), channel.Addr().String())
			} else {
				log.Printf("Failed to read SSH Agent client message: %v, socket: %v", err, conn)
			}
			return
		}
		log.Printf("Read client message code %d, payload length: %d", msgCode, len(payload))

		// Check if it's a SSH Agent extension message for us.
		// Handle the request according to the dispatcher table.
		if msgCode == ssh.SSHAgentcExtension {
			var req ssh.SSHAgentExtensionRequest
			if err := ssh.LengthPrefixUnmarshal(payload, &req); err != nil {
				log.Printf("Failed to unmarshal SSH Agent extension request: %v", err)
				return
			}

			log.Printf("Received SSH Agent extension: %v, payload len: %v", req.ExtensionType, len(req.ExtensionData))
			if handler, ok := extensionDispatcher[req.ExtensionType]; ok {
				log.Printf("Dispatching LUCI SSH extension: %s", req.ExtensionType)
				code, payload := handler(req.ExtensionData)
				channel.WriteMessage(code, payload)
				continue
			}
		}

		// If our agent didn't handle the request, proxy it to upstream.
		log.Printf("Forwarding SSH agent message %d to upstream", msgCode)
		if err := upChannel.WriteMessage(msgCode, payload); err != nil {
			log.Printf("Failed to write message to upstream socket: %v", err)
			return
		}
		msgCode, resp, err := upChannel.ReadMessage()
		if err != nil {
			log.Printf("Failed to read message from upstream socket: %v", err)
			return
		}
		if err := channel.WriteMessage(msgCode, resp); err != nil {
			log.Printf("Failed to write message to client: %v", err)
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
				log.Printf("Socket listener closed.")
			} else {
				log.Printf("Failed to accept connection: %v", err)
			}
			return
		}

		// Spawn a goroutine to handle each client.
		go handleClient(conn, a.upstream)
	}
}
