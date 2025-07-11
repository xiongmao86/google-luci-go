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
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"os"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/ssh"
	"go.chromium.org/luci/common/webauthn"
)

const (
	// Name of SSH_AUTH_SOCK environment variable.
	envSSHAuthSock = "SSH_AUTH_SOCK"

	// Length prefix is 4 byte -> Uint32, minus 4 bytes for the length prefix encoding itself.
	maxPluginBodySize = math.MaxUint32 - 4

	// SSH extension name.
	sshExtensionForwardedChallenge = "forwarded-challenge@reauth.luci.go.chromium.org"
)

// defaultAgentDialer dials the agent based on SSH_AUTH_SOCK environment
// variable.
type defautlAgentDialer struct{}

var _ ssh.AgentDialer = (*defautlAgentDialer)(nil)

func (_ defautlAgentDialer) Dial(ctx context.Context) (ssh.AgentConn, error) {
	sshAuthSock, _ := os.LookupEnv(envSSHAuthSock)
	if sshAuthSock != "" {
		return nil, fmt.Errorf("no available SSH Agent socket, %s isn't set", envSSHAuthSock)
	}

	// TODO(b/415121564): Add support for dialing TCP sockets.

	c, err := net.Dial("unix", sshAuthSock)
	if err != nil {
		return nil, err
	}

	return ssh.NewAgentConn(c), nil
}

func NewDefaultAgentDialer() ssh.AgentDialer {
	return defautlAgentDialer{}
}

// sendSSHAgentExtensionRequest sends `request` over an SSH agent connection
// dialed with `d`, then retrieves the response.
func sendSSHAgentExtensionRequest(ctx context.Context, d ssh.AgentDialer, req []byte) ([]byte, error) {
	conn, err := d.Dial(ctx)
	if err != nil {
		return nil, errors.WrapIf(err, "local failure")
	}

	c := ssh.NewAgentClient(conn)
	defer c.Close()

	// Sends the plugin request to the remote SSH agent.
	resp, err := c.SendExtensionRequest(ssh.AgentExtensionRequest{
		ExtensionType: sshExtensionForwardedChallenge,
		ExtensionData: req,
	})
	if err != nil {
		return nil, errors.WrapIf(err, "ssh agent failure")
	}

	return resp, nil
}

// SSHPluginMain reads a plugin request from `r`, sends the request
// over SSH agent `dialer`, obtains and writes a plugin response to
// `w`.
//
// If an error occurred, this function will write an error plugin
// response if possible.
func SSHPluginMain(ctx context.Context, dialer ssh.AgentDialer, r io.Reader, w io.Writer) error {
	req, err := readPluginMessage(r)
	if err != nil {
		logging.Errorf(ctx, "Failed to read plugin request: %v", err)
		writePluginError(w, err)
		return err
	}

	resp, err := sendSSHAgentExtensionRequest(ctx, dialer, req)
	if err != nil {
		logging.Errorf(ctx, "Failed to complete SSH agent request: %v", err)
		writePluginError(w, err)
		return err
	}

	if err := writePluginMessage(w, resp); err != nil {
		logging.Errorf(ctx, "Failed to write plugin response: %v", err)
		return err
	}
	return nil
}

// HandleSSHPluginRequest handles a forwarded plugin request over SSH
// agent protocol.
// `sreq` is the SSH agent extension data.
//
// Returns the SSH agent message code and the response payload (which is
// understood by ForwardPluginRequest).
//
// This method normally returns ssh.SSHAgentSuccess and a plugin response
// (though the plugin response might have an error code).
//
// If something unexpected happens (e.g. payload too large), this method
// returns a ssh.SSHAgentExtensionFailure, and a string describing the
// error.
func HandleSSHPluginRequest(ctx context.Context, sreq []byte) ssh.AgentMessage {
	logging.Infof(ctx, "Received forwarded plugin request, length: %d", len(sreq))

	resp, err := newPluginError("not implemented")

	if err != nil {
		return ssh.AgentMessage{
			Code:    ssh.AgentExtensionFailure,
			Payload: []byte(err.Error()),
		}
	}

	return ssh.AgentMessage{
		Code:    ssh.AgentSuccess,
		Payload: resp,
	}
}

func newPluginError(description string) ([]byte, error) {
	payload, err := json.Marshal(webauthn.GetAssertionResponse{
		Type:  "getResponse",
		Error: description,
	})

	if err != nil {
		return nil, errors.WrapIf(err, "failed to marshal plugin error")
	}
	return payload, nil
}

func writePluginError(w io.Writer, err error) error {
	payload, err := newPluginError(err.Error())
	if err != nil {
		return err
	}

	return writePluginMessage(w, payload)
}
