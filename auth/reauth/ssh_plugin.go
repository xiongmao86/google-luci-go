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

// ForwardPluginRequest forwards a ReAuth (read from `r`) over SSH agent dialed
// with `d`, then retrieves and write the response to `w`.
//
// If error occurs, this method writes a plugin error to `w` (if possible) and
// will log to `ctx` and return the error.
func ForwardPluginRequest(ctx context.Context, d ssh.AgentDialer, r io.Reader, w io.Writer) error {
	conn, err := d.Dial(ctx)
	if err != nil {
		logging.Errorf(ctx, "%v", err)
		writePluginError(w, errors.WrapIf(err, "local failure"))
		return err
	}

	c := ssh.NewAgentClient(conn)
	defer c.Close()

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

// Read a framed plugin request, returns the request body after stripping the
// plugin message's length prefix.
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
