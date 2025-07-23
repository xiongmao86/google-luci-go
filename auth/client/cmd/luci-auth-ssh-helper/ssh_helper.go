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
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path"

	"go.chromium.org/luci/auth/reauth"
	"go.chromium.org/luci/common/errors"
	luciflag "go.chromium.org/luci/common/flag"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/common/ssh"
	"go.chromium.org/luci/common/webauthn"
)

// SSH Helper mode.
type helperMode string

const (
	modePassthrough helperMode = "passthrough"

	// TODO(b/415121564): standalone (agent daemon) mode
)

type runFlags struct {
	// This helper's operation mode.
	Mode helperMode

	// If set, logs debug info to os.Stderr. This will mess up an interactive
	// SSH tty.
	Verbose bool

	// Args to be passed to the `ssh`` binary.
	SSHArgs []string
}

// parseArgsOrDie parses command line arguments (usually os.Args).
//
// It prints help message to os.Stderr and exits the program on failure.
func parseArgsOrDie(osArgs []string) runFlags {
	var f runFlags

	arg0, args := path.Base(osArgs[0]), osArgs[1:]
	fs := flag.NewFlagSet(arg0, flag.ContinueOnError)
	fs.Var(
		luciflag.NewChoice(
			(*string)(&f.Mode),
			string(modePassthrough),
		),
		"mode",
		fmt.Sprintf("Operation mode, choose from: %v, default: %v", modePassthrough, modePassthrough),
	)

	fs.BoolVar(&f.Verbose, "verbose", false, "Enables verbose logging. This might mess up the SSH terminal output")

	// Add some extra info to usage.
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "%v receives ReAuth security key challenges from an SSH session.\n\n", arg0)
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  * To replace `ssh` command: `%v -- [ssh_opts] [user@]host`\n", arg0)
		fmt.Fprintf(os.Stderr, "    You must use \"--\" to mark the beginning of ssh arguments.\n")
		fmt.Fprintf(os.Stderr, "\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		} else {
			fmt.Fprintln(os.Stderr, err)
			fs.Usage()
			os.Exit(2)
		}
	}

	// Default mode
	if f.Mode == "" {
		f.Mode = modePassthrough
	}

	f.SSHArgs = fs.Args()

	return f
}

const (
	envSSHAuthSock = "SSH_AUTH_SOCK"
)

func forwardedChallengeHandler(payload []byte) ssh.AgentMessage {
	// TODO(b/415121564): Implement this and send payload to a local security
	// key handler.

	resp, err := json.Marshal(
		webauthn.GetAssertionResponse{
			Type:  "getResponse",
			Error: "not implemented",
		})

	if err != nil {
		return ssh.AgentMessage{
			Code:    ssh.AgentExtensionFailure,
			Payload: []byte(fmt.Sprintf("agent handler failure: %v", err)),
		}
	}

	return ssh.AgentMessage{
		Code:    ssh.AgentSuccess,
		Payload: resp,
	}
}

func newUnixSocket() (net.Listener, error) {
	// Create a UNIX socket.
	tempFile, err := os.CreateTemp("", "luci_ssh_agent.")
	if err != nil {
		log.Fatalf("Failed to create temporary file for socket: %v", err)
	}
	tempSocketPath := tempFile.Name()
	tempFile.Close()
	os.Remove(tempSocketPath)

	l, err := net.ListenUnix("unix", &net.UnixAddr{
		Name: tempSocketPath,
		Net:  "unix",
	})

	if err != nil {
		return nil, err
	}

	l.SetUnlinkOnClose(true)
	return l, nil
}

// getListenerConnectStr returns a string that can be passed as the SSH_AUTH_SOCK environment variable
func getListenerConnectStr(l net.Listener) string {
	a := l.Addr()
	switch a.Network() {
	case "unix":
		return a.String()
	default:
		// We shouldn't be creating a listener that can't run agent server.
		// For example, udp or unixgram.
		panic(fmt.Sprintf("Listener type %v can't be used.", a.Network()))
	}
}

func sshHelperMain(ctx context.Context, f runFlags) error {
	upstreamAddr, _ := os.LookupEnv(envSSHAuthSock)
	if upstreamAddr == "" {
		logging.Warningf(ctx, "SSH_AUTH_SOCK isn't set.")
	} else {
		logging.Infof(ctx, "Local SSH_AUTH_SOCK is %v", upstreamAddr)
	}

	upstreamDialer := ssh.UpstreamWithFallback{Upstream: upstreamAddr}

	listener, err := newUnixSocket()
	if err != nil {
		return errors.WrapIf(err, "failed to create agent listener")
	}
	listenerConnectStr := getListenerConnectStr(listener)
	logging.Infof(ctx, "LUCI SSH Agent listening on: %v", listenerConnectStr)

	agent := ssh.ExtensionAgent{
		UpstreamDialer: upstreamDialer,
		Listener:       listener,
		Dispatcher: map[string]ssh.AgentExtensionHandler{
			reauth.SSHExtensionForwardedChallenge: forwardedChallengeHandler,
		},
	}

	listenerCtx := ctx
	if !f.Verbose {
		// Discard logs unless verbose flag is set to avoid mixing logs with SSH command's stdout and stderr.
		listenerCtx = (&gologger.LoggerConfig{Out: io.Discard}).Use(ctx)
	}

	go agent.ListenLoop(listenerCtx)
	defer agent.Close()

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
	sshArgs = append(sshArgs, f.SSHArgs...)

	logging.Infof(ctx, "Running SSH with args: %#v", sshArgs)

	cmd := exec.Command(sshPath, sshArgs...)
	cmd.Env = append(
		os.Environ(),
		fmt.Sprintf("SSH_AUTH_SOCK=%s", listenerConnectStr),
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Start()

	return cmd.Wait()
}
