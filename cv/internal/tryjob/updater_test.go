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

package tryjob

import (
	"context"
	"testing"

	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/server/tq/tqtesting"
)

type mockRNCall struct {
	run  common.RunID
	evts TryjobUpdatedEvents
}

type mockRN struct {
	calls []*mockRNCall
}

func (r *mockRN) NotifyTryjobsUpdated(ctx context.Context, run common.RunID, evts TryjobUpdatedEvents) {
	r.calls = append(r.calls, &mockRNCall{run, evts})
}

type returnValues struct {
	s   Status
	r   *Result
	err error
}
type mockBackend struct {
	calls   []*Tryjob
	returns []*returnValues
}

func (b *mockBackend) Update(ctx context.Context, saved *Tryjob) (Status, *Result, error) {
	b.calls = append(b.calls, saved)
	var ret *returnValues
	switch len(b.returns) {
	case 0:
		return 0, nil, nil
	case 1:
		ret = b.returns[0]
	default:
		ret = b.returns[0]
		b.returns = b.returns[1:]
	}
	return ret.s, ret.r, ret.err
}

func (b *mockBackend) Kind() string {
	return "mock"
}

func TestHandleTask(t *testing.T) {
	test := cvtesting.Test{}
	ctx, clean := test.SetUp()
	defer clean()

	rn := &mockRN{}
	mb := &mockBackend{}

	updater := NewUpdater(test.TQDispatcher, rn)
	updater.RegisterBackend(mb)

	// Create a run with 2 tryjobs
	// update a tryjob with an id that doesn't exist
	// update a tryjob with an external id that doesn't exist
	// update a tryjob with neither internal nor external id
	// update a tryjob with mismatching internal and external ids.
	// update one to started status, one to failed. (one with internal, one with external)
	// update started tryjob to started (via other id)
	// Create another run that reuses the started tj
	// update started tj to succeeded.
	// the tj should be succeeded in both runs.

	test.TQ.Run(ctx, tqtesting.StopWhenDrained())
}
