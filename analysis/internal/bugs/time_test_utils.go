// Copyright 2022 The LUCI Authors.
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

package bugs

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// DO NOT MODIFY OR ACCESS DIRECTLY,
// fixedTimeForTesting has to be accessed strictly using
// functions `getFixedNowTimestamp` and `getFixedNowTime`.
// Modifying this value directly in tests will cause tests to fail.
var fixedTimeForTesting time.Time

// GetFixedNowTime returns a fixed instance of time.Time that is captured at
// first time that this method is called and corresponds to now(),
// subsequent calls return the same time instance.
func GetFixedNowTime() time.Time {
	if fixedTimeForTesting.IsZero() {
		fixedTimeForTesting = time.Now()
	}
	return fixedTimeForTesting
}

// GetFixedNowTimestamp returns a fixed timestamp that is based
// on the value returned by `getFixedNowTime`.
func GetFixedNowTimestamp() *timestamppb.Timestamp {
	return timestamppb.New(GetFixedNowTime())
}
