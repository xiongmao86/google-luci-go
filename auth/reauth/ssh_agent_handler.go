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
	"fmt"
	"log"
	"net"
	"os"

	"go.chromium.org/luci/common/errors"
)

const (
	// Name of SSH_AUTH_SOCK environment variable.
	envSshAuthSock = "SSH_AUTH_SOCK"

	// Environment variable that enables SSH Reauth.
	envLuciUseSshReauth = "LUCI_USE_SSH_REAUTH"
)

// A sshAgentHandler forwards a security key challenge to a remote LUCI SSH Agent.
type sshAgentHandler struct{}

func getAgentSocketVar() (string, error) {
	if sshAuthSock, ok := os.LookupEnv(envSshAuthSock); ok {
		return sshAuthSock, nil
	}

	// TODO: Add a override env var here for port-forwarded TCP sockets.

	return "", fmt.Errorf("No available SSH Agent socket, %s isn't set", envSshAuthSock)
}

// Returns the net.Addr for connecting to the socket.
func getAgentSocket() (net.Addr, error) {
	sockAddr, err := getAgentSocketVar()
	if err != nil {
		return nil, err
	}

	// Prefer Unix domain socket.
	if addr, err := net.ResolveUnixAddr("unix", sockAddr); err == nil {
		return addr, nil
	}

	if addr, err := net.ResolveTCPAddr("tcp", sockAddr); err == nil {
		return addr, nil
	}

	return nil, fmt.Errorf("Socket address %s failed to resolve for Unix or TCP", sockAddr)
}

// Returns a LuciSshAgentClientConn by dialing addr.
func createAgentClient(addr net.Addr) (*LuciSshAgentClientConn, error) {
	c, err := net.Dial(addr.Network(), addr.String())
	if err != nil {
		return nil, err
	}
	return &LuciSshAgentClientConn{NewSshAgentChannel(c)}, nil
}

// IsAvailable returns whether SSH Agent Handler is available for ReAuth.
func (sshAgentHandler) IsAvailable() bool {
	if _, ok := os.LookupEnv(envLuciUseSshReauth); !ok {
		log.Printf("%s isn't set, will not attempt ReAuth over SSH helper", envLuciUseSshReauth)
		return false
	}

	addr, err := getAgentSocket()
	if err != nil {
		log.Printf("No available SSH Agent for ReAuth: %v", err)
		return false
	}

	log.Printf("Will attempt SSH Agent ReAuth over: %v", addr)
	return true
}

func (sshAgentHandler) Handle(ctx context.Context, c challenge) (*proposalReply, error) {
	log.Println("sshAgentHandler.Handle() started")
	defer log.Println("sshAgentHandler.Handle() exited")

	addr, err := getAgentSocket()
	if err != nil {
		return nil, errors.WrapIf(err, "no available SSH agent")
	}

	cli, err := createAgentClient(addr)
	if err != nil {
		return nil, errors.WrapIf(err, "failed to connect to SSH agent")
	}

	reply, err := cli.SendU2FChallenge(c)
	if err != nil {
		return nil, err
	}

	return reply, nil
}
