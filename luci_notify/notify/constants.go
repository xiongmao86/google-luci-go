// Copyright 2020 The LUCI Authors.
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

package notify

// Define the constants to use in notify

import (
	"time"
)

const PubsubPostRequestTimeout = 60 * time.Second

// LogdogRequestTimeout is the timeout used when calling LogDog.
// As Logdog request is a component of pubsub post request
// should be smaller than PUBSUB_POST_REQUEST_TIMEOUT
const LogdogRequestTimeout = 30 * time.Second
