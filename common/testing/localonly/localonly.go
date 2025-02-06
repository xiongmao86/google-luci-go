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

package localonly

import (
	"log"
	"os"
	"regexp"
	"testing"
	"time"
)

var bugPattern = regexp.MustCompile(`b/[0-9]+`)

var usernamePattern = regexp.MustCompile(`[a-zA-Z0-9_]+`)

const timeLayout = "2006-01-02"

// Because skips a test in CI and writes a reference to the bug in the logs.
//
// Earlier versions of this function were very friendly and just kind of
// enabled permanent opt-outs.
//
// The new version is mean. It requires a deadline and an owner in the code
// and exhorts you to contact the named person's manager if the deadline is
// missed. It also rejects deadlines that are too far in the future.
//
// Please only use this function to volunteer yourself for cleaning up a
// local-only test and not as a mechanism for assigning tasks to others.
func Because(t testing.TB, bug string, owner string, deadline string) {
	if !bugPattern.MatchString(bug) {
		log.Fatal(`Local only tests are technical debt. You must include a valid bug number.`)
	}
	if !usernamePattern.MatchString(owner) {
		log.Fatal(`Local only tests are technical debt. You must include an owner responsible for removing it.`)
	}
	parsedDeadline, err := time.ParseInLocation(timeLayout, deadline, time.UTC)
	if err != nil {
		log.Fatal(`Local only tests are technical debt. You must include a deadline in YYYY-MM-DD format.`)
	}
	utcNow := time.Now().UTC()
	if utcNow.After(parsedDeadline) {
		log.Fatalf(`Local only tests are technical debt. Current UTC time %v is after deadline %v. Blame owner=%v and contact their manager.`, utcNow, parsedDeadline, owner)
	}
	maxDeadline := utcNow.Add(30 * 24 * time.Hour)
	if maxDeadline.After(parsedDeadline) {
		log.Fatalf(`The deadline %v is not acceptable. Deadlines must be 30 days or less in the future.`, maxDeadline)
	}
	if isRunningInCI() {
		t.Skipf("skipping test in CI due to %s", bug)
	} else {
		t.Logf("test is marked local-only due to %s", bug)
	}
}

// Function isRunningInCI guesses whether we are running in a CI.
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
