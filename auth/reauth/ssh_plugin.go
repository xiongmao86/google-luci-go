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
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"os"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/ssh"
)

const (
	// Name of SSH_AUTH_SOCK environment variable.
	envSSHAuthSock = "SSH_AUTH_SOCK"

	// Length prefix is 4 byte -> Uint32, minus 4 bytes for the length prefix encoding itself.
	maxPluginBodySize = math.MaxUint32 - 4

	// SSH extension name.
	sshExtensionForwardedChallenge = "forwarded-challenge@reauth.luci.go.chromium.org"
)

func getAgentSocketVar() (string, error) {
	if sshAuthSock, _ := os.LookupEnv(envSSHAuthSock); sshAuthSock != "" {
		return sshAuthSock, nil
	}

	// TODO: Add a override env var here for port-forwarded TCP sockets.

	return "", fmt.Errorf("no available SSH Agent socket, %s isn't set", envSSHAuthSock)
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
func createAgentClient(addr net.Addr) (*ssh.AgentClient, error) {
	c, err := net.Dial(addr.Network(), addr.String())
	if err != nil {
		return nil, err
	}
	return ssh.NewAgentClient(ssh.NewAgentConn(c)), nil
}

// write `payload` to `w` as a framed plugin message.
func writePluginMessage(w io.Writer, payload []byte) error {
	len := len(payload)
	if len > maxPluginBodySize {
		return fmt.Errorf("payload size exceeds the limit: %d", len)
	}

	if err := binary.Write(w, pluginHeaderOrder, uint32(len)); err != nil {
		return errors.WrapIf(err, "failed to write plugin header")
	}

	if _, err := w.Write(payload); err != nil {
		return errors.WrapIf(err, "failed to write plugin payload")
	}

	return nil
}

func newPluginError(description string) ([]byte, error) {
	payload, err := json.Marshal(pluginResponse{
		Type:        "sign_helper_reply",
		Code:        pluginError,
		ErrorDetail: description,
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

// Read a framed plugin request, outputs the request body after stripping the length prefix.
func readPluginRequest(r io.Reader) ([]byte, error) {
	lenPrefix := make([]byte, 4)
	if _, err := io.ReadFull(r, lenPrefix); err != nil {
		return nil, errors.WrapIf(err, "failed to read length prefix")
	}

	var len uint32
	if _, err := binary.Decode(lenPrefix, pluginHeaderOrder, &len); err != nil {
		return nil, errors.WrapIf(err, "failed to decode length prefix")
	}

	if len > uint32(maxPluginBodySize) {
		return nil, fmt.Errorf("plugin request length too big, got length: %d", len)
	}

	body := make([]byte, len)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, errors.WrapIf(err, "failed to read request body")
	}

	return body, nil
}

// createAgentClient creates a new SSH agent client based on environment
// variables.
//
// If error occurred (e.g. no SSH_AUTH_SOCK), pluginError is written to `w`.
func createAgentClient(w io.Writer) (*ssh.AgentClient, error) {
	a, err := getAgentSocket()
	if err != nil {
		logging.Errorf(ctx, "%v", err)
		writePluginError(w, errors.WrapIf(err, "local failure"))
		return nil, err
	}

	c, err := createAgentClient(a)
	if err != nil {
		logging.Errorf(ctx, "%v", err)
		writePluginError(w, errors.WrapIf(err, "local failure"))
		return nil, err
	}
	logging.Infof(ctx, "Agent client created: %v:%v", a.Network(), a.String())
}

// ForwardPluginRequest forwards a ReAuth (read from `r`) over SSH agent `a`,
// retrieves and write the response to `w`.
//
// If error occurs, this method writes a plugin error to `w` (if possible) and
// will log to `ctx` and return the error.
func ForwardPluginRequest(ctx context.Context, a *ssh.AgentClient, r io.Reader, w io.Writer) error {
	logging.Infof(ctx, "Reading plugin request.")
	req, err := readPluginRequest(r)
	if err != nil {
		logging.Errorf(ctx, "%v", err)
		writePluginError(w, errors.WrapIf(err, "local failure"))
		return err
	}
	logging.Infof(ctx, "Read request payload, length: %d", len(req))

	// Sends the plugin request to the remote SSH agent.
	resp, err := c.SendExtensionRequest(ssh.AgentExtensionRequest{
		ExtensionType: sshExtensionForwardedChallenge,
		ExtensionData: req,
	})
	if err != nil {
		logging.Errorf(ctx, "%v", err)
		writePluginError(w, errors.WrapIf(err, "ssh agent failure"))
		return err
	}
	logging.Infof(ctx, "Got response payload, length: %d", len(resp))

	if err := writePluginMessage(w, resp); err != nil {
		logging.Errorf(ctx, "%v", err)
		return err
	}
	logging.Infof(ctx, "Response written, length: %d", len(resp))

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
