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

// Package testsupport contains helpers for testing the assertion library.
//
// This library is not intended for direct use. It is ONLY used to test the
// inner workings of assert/should and similar libraries.
package testsupport

import (
	"go.chromium.org/luci/common/testing/assert/interfaces"
)

// ZeroTB is a do-nothing test implementation.
//
// Check and Assert both call methods on the test interface, and this can result in
// really confusing error messages or the test being aborted early. In order to prevent this
// we need to pass in an object that satisfies the test interface but doesn't do anything.
//
// Also records the count/arguments of all calls to aid in testing.
type ZeroTB struct {
	HelperCalls  int
	LogCalls     [][]any
	FailCalls    int
	FailNowCalls int
}

func (z *ZeroTB) Helper()         { z.HelperCalls++ }
func (z *ZeroTB) Log(args ...any) { z.LogCalls = append(z.LogCalls, args) }
func (z *ZeroTB) Fail()           { z.FailCalls++ }
func (z *ZeroTB) FailNow()        { z.FailNowCalls++ }

var _ interfaces.TestingTB = (*ZeroTB)(nil)
