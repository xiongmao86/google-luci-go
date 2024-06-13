// Copyright 2024 The LUCI Authors.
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

// Package newauth implements the command for migrating to the new
// auth stack.
package newauth

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/maruel/subcommands"
)

var Command = &subcommands.Command{
	UsageLine: "newauth-migrate",
	ShortDesc: "migrate to the new auth stack",
	LongDesc:  "Migration wizard for the new auth stack",
	Advanced:  true,
	CommandRun: func() subcommands.CommandRun {
		return &commandRun{}
	},
}

type commandRun struct {
	subcommands.CommandRunBase
}

func (*commandRun) Run(a subcommands.Application, args []string, env subcommands.Env) int {
	stdin := bufio.NewReader(os.Stdin)

	fmt.Printf("This is the new auth migration wizard (version 1).\n")
	fmt.Printf("This wizard will help you migrate away from .gitcookies.\n")
	fmt.Printf("You can abort this wizard at any point and run it again later.\n\n")

	doBackups(stdin)
	doSetupHelper()
	doOptIn(stdin)
	doDisableGitcookies()

	fmt.Printf("Wizard has completed successfully.\n")
	fmt.Printf("Things to test: uploading a CL with `git cl upload`\n")
	return 0
}

func doBackups(stdin *bufio.Reader) {
	fmt.Printf("First, we'll back up your existing files.\n")
	skippedBackups := false
	skippedBackups = doBackupFile(userHomeFile(".gitcookies")) || skippedBackups
	skippedBackups = doBackupFile(gitConfigPath()) || skippedBackups
	if skippedBackups {
		fmt.Printf("\nSkipped backing up some files.\n")
		fmt.Printf("Continuing migration will edit/delete these files, so ensure you have backups.\n")
		if !getYN(stdin, "Continue?") {
			fmt.Printf("Aborting\n")
			os.Exit(1)
		}
	}
	fmt.Printf("Finished backups.\n\n")
}

func doBackupFile(p string) (skipped bool) {
	if !fileExists(p) {
		fmt.Printf("Skipping %q because it does not exist\n", p)
		// False because we don't need to warn user
		return false
	}
	p2 := p + ".bak"
	if fileExists(p2) {
		fmt.Printf("Backup %q already exists\n", p2)
		return true
	}
	fmt.Printf("Backing up %q -> %q\n", p, p2)
	copyFile(p, p2)
	return false
}

func doSetupHelper() {
	if _, err := exec.LookPath("git-credential-luci"); err != nil {
		fmt.Printf("Could not find `git-credential-luci` program. Try running `update_depot_tools`.\n")
		os.Exit(1)
	}
	fmt.Printf("Logging you in by running `git credential-luci login`\n\n")
	c := exec.Command("git", "credential-luci", "login")
	attachTerm(c)
	if err := c.Run(); err != nil {
		fmt.Printf("Login command failed: %s\n", err)
		fmt.Printf("Try running `update_depot_tools` and re-running the wizard.\n")
		os.Exit(1)
	}

	for _, host := range gerritHosts {
		doSetupHostHelper(host)
	}

	fmt.Printf("Finished setting up Git credential helper.\n\n")
	fmt.Printf("If you use other Gerrit hosts, edit your Git config and copy the credential helper lines.\n\n")
}

var gerritHosts = []string{
	"chromium",
	"chrome-internal",
}

func doSetupHostHelper(host string) {
	fmt.Printf("Setting up Git credential helper for Gerrit host %q", host)
	c := exec.Command("git", "config", "set", "--global", "--all",
		fmt.Sprintf("credential.https://%s.googlesource.com.helper", host),
		"")
	attachTerm(c)
	if err := c.Run(); err != nil {
		fmt.Printf("git config command failed.\n")
		os.Exit(1)
	}
	c = exec.Command("git", "config", "set", "--global", "--append",
		fmt.Sprintf("credential.https://%s.googlesource.com.helper", host),
		"luci")
	attachTerm(c)
	if err := c.Run(); err != nil {
		fmt.Printf("git config command failed.\n")
		os.Exit(1)
	}
}

func doOptIn(stdin *bufio.Reader) {
	fmt.Printf("Editing config to opt in to new auth stack\n")
	c := exec.Command("git", "config", "set", "--global", "--all",
		"depot-tools.useNewAuthStack", "1")
	attachTerm(c)
	if err := c.Run(); err != nil {
		fmt.Printf("git config command failed.\n")
		os.Exit(1)
	}

	fmt.Printf("\nIf you are a Googler, you can opt in help test the non-Googler authentication flow.\n")
	fmt.Printf("If you are not a Googler, opting in will have no effect.\n")
	fmt.Printf("(This flow will be disabled in the future.)\n")
	if getYN(stdin, "Opt in to non-Googler flow?") {
		fmt.Printf("Editing config to opt in\n")
		c = exec.Command("git", "config", "set", "--global", "--all",
			"depot-tools.newAuthSkipSSO", "1")
		attachTerm(c)
		if err := c.Run(); err != nil {
			fmt.Printf("git config command failed.\n")
			os.Exit(1)
		}
		fmt.Printf("You will have to run this wizard again in the future when this flow is disabled.\n")
		fmt.Printf("Thank you for helping to test this for non-Googler developers.\n")
	}
}

func doDisableGitcookies() {
	fmt.Printf("Checking Git config for gitcookies\n")
	c := exec.Command("git", "config", "--global", "http.gitcookies")
	// Silence output
	_, err := c.Output()
	if exitCode(err) == 0 {
		fmt.Printf("Your config contains configuration for gitcookies.\n")
		fmt.Printf("Removing the config\n")
		c := exec.Command("git", "config", "unset", "--global", "--all",
			"http.gitcookies")
		attachTerm(c)
		if err := c.Run(); err != nil {
			fmt.Printf("git config command failed.\n")
			os.Exit(1)
		}
	}
	p := userHomeFile(".gitcookies")
	if fileExists(p) {
		fmt.Printf("Deleting your .gitcookies file\n")
		if err := os.Remove(p); err != nil {
			fmt.Printf("Encountered error removing .gitcookies file.\n")
			os.Exit(1)
		}
	}
}

func gitConfigPath() string {
	p := userHomeFile(".gitconfig")
	if fileExists(p) {
		return p
	}
	p = userConfigFile("git", "config")
	if fileExists(p) {
		return p
	}
	fmt.Printf("Failed to find Git config file\n")
	os.Exit(1)
	panic("Unreachable")
}

func getYN(stdin *bufio.Reader, prompt string) bool {
	for {
		fmt.Printf("%s (y/n)\n", prompt)
		s, err := stdin.ReadString('\n')
		if err != nil {
			panic(err)
		}
		switch strings.TrimSpace(s) {
		case "y", "yes":
			return true
		case "n", "no":
			return false
		default:
			fmt.Printf("Unrecognized input %q", s)
		}
	}
}

func fileExists(path string) bool {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return false
		} else {
			fmt.Printf("Encountered error checking if file %q exists: %s", path, err)
			os.Exit(1)
			panic("Unreachable")
		}
	} else {
		return true
	}
}

func copyFile(src, dst string) {
	f, err := os.Open(src)
	if err != nil {
		fmt.Printf("Encountered error copying %q to %q: %s", src, dst, err)
		os.Exit(1)
	}
	defer f.Close()
	f2, err := os.Create(dst)
	if err != nil {
		fmt.Printf("Encountered error copying %q to %q: %s", src, dst, err)
		os.Exit(1)
	}
	defer f2.Close() // Ignored error because unlikely and lazy
	_, err = io.Copy(f2, f)
	if err != nil {
		fmt.Printf("Encountered error copying %q to %q: %s", src, dst, err)
		os.Exit(1)
	}
	fi, err := os.Stat(src)
	if err != nil {
		fmt.Printf("Encountered error copying %q to %q: %s", src, dst, err)
		os.Exit(1)
	}
	if err := os.Chmod(dst, fi.Mode()); err != nil {
		fmt.Printf("Encountered error copying %q to %q: %s", src, dst, err)
		os.Exit(1)
	}
}

func attachTerm(c *exec.Cmd) {
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	ok := errors.As(err, &ee)
	if !ok {
		fmt.Printf("Encountered unexpected error from running command: %s", err)
		os.Exit(1)
	}
	return ee.ExitCode()
}

var userHome = sync.OnceValue(func() string {
	s, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("Encountered error getting user HOME directory: %s", err)
		os.Exit(1)
	}
	return s
})

func userHomeFile(path ...string) string {
	return filepath.Join(append([]string{userHome()}, path...)...)
}

var userConfig = sync.OnceValue(func() string {
	s, err := os.UserConfigDir()
	if err != nil {
		fmt.Printf("Encountered error getting user config directory: %s", err)
		os.Exit(1)
	}
	return s
})

func userConfigFile(path ...string) string {
	return filepath.Join(append([]string{userConfig()}, path...)...)
}
