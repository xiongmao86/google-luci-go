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
	"encoding/json"
	"fmt"

	"go.chromium.org/luci/common/errors"
)

// SSH agent extension names. They serves as request identifiers and need to remain backward
// compatible.
const (
	// Perform U2F challenge.
	luciSshAgentExtensionU2FChallenge = "u2f-challenge@luci-ssh-agent.reauth.chromium.org"
)

// LuciSshAgentClientConn runs on a remote machine, whose ReAuth requests
// should be forwarded via a SSH Agent socket for processing.
type LuciSshAgentClientConn struct {
	channel SshAgentChannel
}

// Returns a SshAgentExtensionRequest that performs a U2F challenge.
func (c *LuciSshAgentClientConn) SendU2FChallenge(ch challenge) (*proposalReply, error) {
	payload, err := json.Marshal(ch)
	if err != nil {
		return nil, errors.WrapIf(err, "failed to marshal challenge: ")
	}

	resp, err := c.send(SshAgentExtensionRequest{
		ExtensionType: luciSshAgentExtensionU2FChallenge,
		ExtensionData: payload,
	})

	var reply proposalReply
	if err := json.Unmarshal(resp, &reply); err != nil {
		return nil, errors.WrapIf(err, "failed to unmarshal proposal reply: ")
	}

	return &reply, nil
}

// Send sends `req` to the agent for processing, and returns the response.
func (c *LuciSshAgentClientConn) send(req SshAgentExtensionRequest) ([]byte, error) {
	if err := c.channel.WriteMessage(SshAgentcExtension, req); err != nil {
		return nil, errors.WrapIf(err, "failed to write request")
	}

	code, resp, err := c.channel.ReadMessage()
	if err != nil {
		return nil, errors.WrapIf(err, "failed to read response")
	}

	switch code {
	case SshAgentSuccess:
		return resp, nil
	case SshAgentFailure:
		return nil, fmt.Errorf("extension request failed (SSH_AGENT_FAILURE), response: %v", resp)
	case SshAgentExtensionFailure:
		// Agent understood the extension, but failed to handle it.
		return nil, fmt.Errorf("extension request failed (SSH_AGENT_EXTENSION_FAILURE): %s", string(resp))
	default:
		return nil, fmt.Errorf("agent's response code doesn't make sense: %v, response body: %v", code, resp)
	}
}
