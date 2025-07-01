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
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"slices"
)

type LuciSshAgent struct {
	// Upstream SSH_AUTH_SOCK.
	upstream string

	listener net.Listener
}

// Creates a New LuciSshAgent that serves on a Unix Domain Socket.
// Returns the agent, and a cleanup function (which should be called with a defer).
func NewUnixSocketAgent(upstreamSshAgent string) (*LuciSshAgent, func(), error) {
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

	agent := &LuciSshAgent{
		upstream: upstreamSshAgent,
		listener: listener,
	}

	cleanupFn := func() {
		for _, fn := range slices.Backward(cleanupFns) {
			fn()
		}
	}
	return agent, cleanupFn, nil
}

// ConnectString returns a string that can be passed as SSH_AUTH_SOCK to
// a child process (e.g. ssh) to use this LuciSshAgent.
func (a LuciSshAgent) ConnectString() string {
	return a.listener.Addr().String()
}

// Dial the `upstream` SSH_AUTH_SOCK, if it fails for any reason, use the fallback
// "always respond with SSH agent failure" channel.
func ensureUpstreamSshAuthSockWithFallback(upstream string) SshAgentChannel {
	if upstream == "" {
		log.Printf("No upstream SSH_AUTH_SOCK.")
		log.Printf("Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return NewSshAgentAlwaysReplyFailure()
	}

	upConn, err := net.Dial("unix", upstream)
	if err != nil {
		log.Printf("Failed to dial upstream SSH_AUTH_SOCK, %v", err)
		log.Printf("Will proceeed without an upstream, the first SSH authentication will likely fail.")
		return NewSshAgentAlwaysReplyFailure()
	}

	log.Printf("Upstream socket dialed: %v", upConn.RemoteAddr())
	return NewSshAgentChannel(upConn)
}

func handleU2FChallenge(payload []byte) (responseCode uint8, responsePayload []byte) {
	log.Printf("Handling U2F challenge.")
	var c challenge
	if err := json.Unmarshal(payload, &c); err != nil {
		log.Printf("Failed to unmarshal u2f challenge: %v", err)
		return SshAgentFailure, []byte{}
	}

	h := localSKHandler{facetID: reAuthOrigin}
	if !h.IsAvailable() {
		log.Println("Local security key handler isn't available.")
		return SshAgentFailure, []byte{}
	}

	// Call local SK handler.
	ctx := context.Background()
	reply, err := h.Handle(ctx, c)
	ctx.Done()

	if err != nil {
		log.Printf("Local security key handler failed: %v", err)
		return SshAgentExtensionFailure, fmt.Appendf(nil, "ReAuth failed in LUCI SSH helper: %v", err)
	}

	respPayload, err := json.Marshal(reply)
	if err != nil {
		log.Printf("Failed to marshal u2f challenge response: %v", err)
		return SshAgentExtensionFailure, fmt.Appendf(nil, "ReAuth failed in LUCI SSH helper: %v", err)
	}

	return SshAgentSuccess, respPayload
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
	luciSshAgentExtensionU2FChallenge: handleU2FChallenge,
}

// Message loop for client connection. Should be called in a goroutine.
//
// `upstream` is the upstream SSH_AUTH_SOCK address, or "" if there's
// no upstream.
func handleClient(conn net.Conn, upstream string) {
	channel := NewSshAgentChannel(conn)
	defer channel.Close()

	upChannel := ensureUpstreamSshAuthSockWithFallback(upstream)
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
		if msgCode == SshAgentcExtension {
			var req SshAgentExtensionRequest
			if err := LengthPrefixUnmarshal(payload, &req); err != nil {
				log.Printf("Failed to unmarshal SSH Agent extension request: %v", err)
				return
			}

			log.Printf("Received SSH Agent extension: %v, payload len: %v", req.ExtensionType, len(req.ExtensionData))
			if handler, ok := extensionDispatcher[req.ExtensionType]; ok {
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

// ListenLoop causes LuciSshAgent to start accepting client connections.
//
// It should be called in a goroutine to handle requests.
func (a LuciSshAgent) ListenLoop() {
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
