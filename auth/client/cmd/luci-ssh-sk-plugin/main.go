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
package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"os"

	"go.chromium.org/luci/auth/reauth"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/ssh"
)

const (
	// Name of SSH_AUTH_SOCK environment variable.
	envSSHAuthSock = "SSH_AUTH_SOCK"
)

func getAgentSocketVar() (string, error) {
	if sshAuthSock, _ := os.LookupEnv(envSSHAuthSock); sshAuthSock != "" {
		return sshAuthSock, nil
	}

	// TODO: Add a override env var here for port-forwarded TCP sockets.

	return "", fmt.Errorf("No available SSH Agent socket, %s isn't set", envSSHAuthSock)
}

// Returns the net.Addr for connecting to the socket.
func getAgentSocket() (net.Addr, error) {
	sockAddr, err := getAgentSocketVar()
	if err != nil {
		return nil, err
	}

	if addr, err := net.ResolveUnixAddr("unix", sockAddr); err == nil {
		return addr, nil
	}

	return nil, fmt.Errorf("Socket address %s isn't supported", sockAddr)
}

// Returns a LuciSSHAgentClientConn by dialing addr.
func createAgentClient(addr net.Addr) (*reauth.LuciSSHAgentClient, error) {
	c, err := net.Dial(addr.Network(), addr.String())
	if err != nil {
		return nil, err
	}
	return reauth.NewLuciSSHAgentClient(ssh.NewSSHAgentChannel(c)), nil
}

// TODO: Pull plugin_* to a common package?
type pluginResponse struct {
	Type         string             `json:"type"`
	Code         pluginResultCode   `json:"code"`
	ErrorDetail  string             `json:"errorDetail"`
	ResponseData pluginResponseData `json:"responseData"`
}

type pluginResponseData struct {
	AppIDHash     string `json:"appIdHash"`
	ChallengeHash string `json:"challengeHash"`
	KeyHandle     string `json:"keyHandle"`
	Version       string `json:"version"`
	SignatureData string `json:"signatureData"`
}

type pluginResultCode int

const (
	noError       pluginResultCode = 0
	unknownError  pluginResultCode = -127
	touchRequired pluginResultCode = 0x6985
)

// pluginHeaderOrder is the byte order for signing plugin message headers.
var pluginHeaderOrder = binary.LittleEndian
var pluginMaxBodySize = math.MaxInt32 - 4

func writePluginMessageOrDie(payload []byte) {
	len := len(payload)
	if len > pluginMaxBodySize {
		log.Fatalf("payload size exceeds the limit: %d", len)
	}

	header := make([]byte, 4)
	if _, err := binary.Encode(header, pluginHeaderOrder, uint32(len)); err != nil {
		log.Fatalf("failed to encode plugin header: %v", err)
	}

	if _, err := os.Stdout.Write(header); err != nil {
		log.Fatalf("failed to write to stdout")
	}

	if _, err := os.Stdout.Write(payload); err != nil {
		log.Fatalf("failed to write to stdout")
	}
}

// Creates a []byte that represents a plugin error according to custom handler's plugin protocol.
func writePluginErrorOrDie(description string) {
	resp, err := json.Marshal(pluginResponse{
		Type:        "sign_helper_reply",
		Code:        unknownError,
		ErrorDetail: description,
	})

	if err != nil {
		log.Fatalf("failed to marshal plugin response: %v", err)
		return
	}

	writePluginMessageOrDie(resp)
}

// Read a authentication plugin request.
func readPluginRequest() ([]byte, error) {
	lenPrefix := make([]byte, 4)
	if _, err := io.ReadFull(os.Stdin, lenPrefix); err != nil {
		return nil, errors.WrapIf(err, "failed to read length prefix")
	}

	var len uint32
	if _, err := binary.Decode(lenPrefix, pluginHeaderOrder, &len); err != nil {
		return nil, errors.WrapIf(err, "failed to decode length prefix")
	}

	if len > uint32(pluginMaxBodySize) {
		return nil, fmt.Errorf("plugin request length too big, got length: %d", len)
	}

	body := make([]byte, len)
	if _, err := io.ReadFull(os.Stdin, body); err != nil {
		return nil, errors.WrapIf(err, "failed to read request body")
	}

	return body, nil
}

// A plugin that performs U2F challenge via the LUCI SSH Agent. It's meant to
// be used with ReAuth custom handler.
//
// This executable receives a ReAuth signing request, forwards it via a SSH
// Agent extension to a different machine (e.g. a developer's workstation
// with a physical security key) with LUCI SSH Agent running, and retrieves
// the signing response.
func main() {
	a, err := getAgentSocket()
	if err != nil {
		writePluginErrorOrDie(err.Error())
		return
	}

	c, err := createAgentClient(a)
	if err != nil {
		writePluginErrorOrDie(err.Error())
		return
	}

	req, err := readPluginRequest()
	if err != nil {
		writePluginErrorOrDie(err.Error())
		return
	}

	resp, err := c.SendPluginU2FChallenge(req)
	if err != nil {
		writePluginErrorOrDie(err.Error())
		return
	}

	writePluginMessageOrDie(resp)
}
