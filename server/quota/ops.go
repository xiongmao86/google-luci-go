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

package quota

import (
	"go.chromium.org/luci/server/quota/quotapb"
)

// NOTE: the operator encodings only have to match the exact same version of the
// current lua script(s). These are not persisted to Redis and so don't need to
// have nearly the same robustness re: versioning.

type opTag int

const (
	updateOpTag opTag = iota
	resetOpTag
	setOpTag
)

type policyRef struct {
	PolicyIdx      int // this+NumAccountKeys == KEYS index
	PolicyNamesIdx int // index in PolicyNames
}

type opWrapper struct {
	Tag opTag
	Op  interface{}
}

type updateOp struct {
	AccountIdx int
	PolicyRef  policyRef

	Delta      int64
	OverflowOK bool
}

type resetOp struct {
	AccountIdx int
	PolicyRef  policyRef

	Mode quotapb.ResetOp_Mode
}

type setOp struct {
	AccountIdx int
	PolicyRef  *policyRef // optional

	Value      int64
	OverflowOK bool
}

type scriptArg struct {
	// Number of seconds that the requestID will be remembered for.
	RequestIDExpirationSecs int

	// The full list of PolicyNames; policyRef.PolicyNamesIdx indexes into this.
	PolicyNames []string

	// The full list of ops to work on.
	Ops []opWrapper
}
