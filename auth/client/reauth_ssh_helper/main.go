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

package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"

	"go.chromium.org/luci/auth/reauth"
)

const (
	modeSSHAgentProxy = "ssh-agent-proxy"
)

func main() {
	// TODO: More modes are necessary for non-typical machine setups.
	// Consider supporting TCP port-forwarding at least (for Windows machine).
	mode := flag.String(
		"mode",
		modeSSHAgentProxy,
		fmt.Sprintf("Operation mode, choose one of: %s", modeSSHAgentProxy),
	)

	flag.Parse()

	var upstreamSSHAuthSock string

	switch *mode {
	case modeSSHAgentProxy:
		upstreamSSHAuthSock = os.Getenv("SSH_AUTH_SOCK")
		if upstreamSSHAuthSock == "" {
			log.Fatal("SSH_AUTH_SOCK environment variable is not set")
		}
	}

	agent, err := reauth.NewUnixSocketAgent(upstreamSSHAuthSock)
	if err != nil {
		log.Printf("Failed to start SSH Agent: %v", err)
	}
	defer agent.Close()
	go agent.ListenLoop()

	// Start the real SSH command.
	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		log.Printf("SSH binary not found: %v", err)
	}
	sshArgs := []string{
		// Inject agent forwarding flag.
		"-o", "ForwardAgent=yes",

		// Don't use existing Control channels. If set to yes, SSH client will
		// reuse an existing SSH session that isn't using the helper's
		// SSH_AUTH_SOCK.
		"-o", "ControlMaster=no",
		"-o", "ControlPath=no",
	}
	sshArgs = append(sshArgs, flag.Args()...)

	log.Printf("%v", sshArgs)

	cmd := exec.Command(sshPath, sshArgs...)
	cmd.Env = append(
		os.Environ(),
		fmt.Sprintf("SSH_AUTH_SOCK=%s", agent.ConnectString()),
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Start()

	if err := cmd.Wait(); err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			os.Exit(exitError.ExitCode())
		} else {
			os.Exit(1)
		}
	}
}
