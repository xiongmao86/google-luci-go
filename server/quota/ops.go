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

import "context"

// An Op is an operation that applies a change to an Account, usually under the
// constraints of a Policy.
type Op interface {
	Do(ctx context.Context, requestID string) error
	isOp()
}

// UpdateOp makes a differential change to an Account balance.
type UpdateOp struct {
	Account string
	Policy  PolicyRef

	// Delta is the number of units to add (or subtract) from the given Account.
	//
	// If adding this to the current Account balance would bring the balance
	// outside of (0, Policy.limit), this operation will FAIL (unless OverflowOK
	// is set).
	Delta int64

	// If set, this UpdateOp can bring the account balance out of bounds;
	// A positive Delta will be allowed to bring the account balance above the
	// Policy.limit, and a negative Delta will be allowed to bring the account
	// balance below zero.
	//
	// NOTE: Regardless of this setting, Policy.replenish will never cause an
	// Account to go out of (0, Policy.limit), or cause an Account already in such
	// a state to go MORE out of bounds. These modes only affect the behavior of
	// UpdateOp.Delta.
	OverflowOK bool
}

func (UpdateOp) isOp() {}

// Do is a shorthand to apply this operation by itself and is identical to
//
//   Atomically(ctx, requestID, o)
func (o UpdateOp) Do(ctx context.Context, requestID string) error {
	return Atomically(ctx, requestID, o)
}

// ResetOpMode sets the behavior of ResetOp.
type ResetOpMode int

const (
	// ResetDefault specifies that the ResetOp should reset the Account balance to
	// Policy.default.
	ResetDefault ResetOpMode = iota

	// ResetLimit specifies that the ResetOp should reset the Account balance to
	// Policy.limit.
	ResetLimit
)

// ResetOp resets an Account to one of the values specified in the Policy.
type ResetOp struct {
	Account string
	Policy  PolicyRef

	Kind ResetOpMode
}

func (ResetOp) isOp() {}

// Do is a shorthand to apply this operation by itself and is identical to
//
//   Atomically(ctx, requestID, o)
func (o ResetOp) Do(ctx context.Context, requestID string) error {
	return Atomically(ctx, requestID, o)
}

// SetOp sets the balance on an account to a specific value, ignoring Policy.
type SetOp struct {
	Account string

	Value int64
}

func (SetOp) isOp() {}

// Do is a shorthand to apply this operation by itself and is identical to
//
//   Atomically(ctx, requestID, o)
func (o SetOp) Do(ctx context.Context, requestID string) error {
	return Atomically(ctx, requestID, o)
}
