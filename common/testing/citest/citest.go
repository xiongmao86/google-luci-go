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

// Package citest inspects the environment and determines whether we are
// running in a CI environment or an environment where the user has specifically
// requested integration tests.
package citest

import (
	"fmt"
	"log"
	"os"
	"regexp"
	"testing"
)

var projectPattern = regexp.MustCompile(`[A-Z][A-Z_]*[A-Z]`)
var bugPattern = regexp.MustCompile(`b/[0-9]+`)

// Function isRunningInCI guesses whether we are running in CI.
func isRunningInCI() bool {
	switch {
	case os.Getenv("CI") != "":
		return true
	case os.Getenv("SWARMING_HEADLESS") != "":
		return true
	case os.Getenv("CHROME_HEADLESS") != "":
		return true
	}
	return false
}

// Fucntion wantIntegrationTests returns true if we want integraion tests based on the environment.
func wantIntegrationTests(project string) bool {
	if !projectPattern.MatchString(project) {
		log.Fatal(`Project must be all caps, joined with underscores, like SWARMING or DEVICE_MANAGER`)
	}
	switch {
	case os.Getenv(fmt.Sprintf("%s_INTEGRATION_TESTS", project)) != "":
		return true
	case os.Getenv("INTEGRATION_TESTS") != "":
		return true
	}
	return false
}

// CITest skips a test in a project unless we detect a CI environment or
// we set INTEGRATION_TESTS or PROJECT_NAME_INTEGRATION_TESTS
func CITest(t *testing.T, project string) {
	wantIntegrationTests := wantIntegrationTests(project)
	switch {
	case isRunningInCI():
		return
	case wantIntegrationTests:
		return
	}
	t.Skipf("skipping ci test in project %q", project)
}

// LocalOnlyBecause skips a test in CI and writes a reference to the bug in the logs.
//
// This function is a kinder alternative to t.Skip(...) for tests that work okay locally
// but are breaking for various reasons in CI.
//
// Please do not use this function as an excuse to write bad tests.
//
// In a perfect world, this function would never be used.
func LocalOnlyBecause(t testing.TB, bug string) {
	if !bugPattern.MatchString(bug) {
		log.Fatal(`Local only tests are technical debt. You must include a valid bug number.`)
	}
	if isRunningInCI() {
		t.Skipf("skipping test in CI due to %s", bug)
	} else {
		t.Logf("test is marked local-only due to %s", bug)
	}
}
