// Copyright 2021 The LUCI Authors.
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

package pubsub

import (
	"context"
	"sync"

	"cloud.google.com/go/pubsub"
)

// Fake is a fake PubSub client for tests.
type Fake struct {
	runEnded Topic
}

// NewFakeClient creates a fake Pubsub Client.
func NewFakeClient() Client {
	return &Fake{runEnded: &FakeTopic{pres: &fakePublishResult{sid: "server-id-1"}}}
}

// RunEnded returns the topic for RunEnded events.
func (fc *Fake) RunEnded() Topic {
	return fc.runEnded
}

// FakeTopic is a fake Topic for tests.
type FakeTopic struct {
	presMu sync.RWMutex
	pres   PublishResult

	preqMu sync.RWMutex
	preq   []*pubsub.Message
}

type fakePublishResult struct {
	sid string
	err error
}

// Publish records a given message and returns the preset PublishResult.
func (ft *FakeTopic) Publish(ctx context.Context, msg *pubsub.Message) PublishResult {
	ft.presMu.RLock()
	ft.preqMu.Lock()
	defer ft.presMu.RUnlock()
	defer ft.preqMu.Unlock()
	ft.preq = append(ft.preq, msg)
	return ft.pres
}

// Requests returns all the messages that Publish received.
func (ft *FakeTopic) Requests() []*pubsub.Message {
	ft.preqMu.RLock()
	defer ft.preqMu.RUnlock()
	cpy := make([]*pubsub.Message, len(ft.preq))
	copy(cpy, ft.preq)
	return cpy
}

// MockPublishResult mocks the PublishResult to be returned by Publish.
func (ft *FakeTopic) MockPublishResult(sid string, err error) {
	ft.presMu.Lock()
	ft.pres.(*fakePublishResult).sid, ft.pres.(*fakePublishResult).err = sid, err
	ft.presMu.Unlock()
}

func (ft *fakePublishResult) Get(ctx context.Context) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
		return ft.sid, ft.err
	}
}

// Ensure that the fake struct(s) implement all the interfaces
var _ Client = (*Fake)(nil)
var _ Topic = (*FakeTopic)(nil)
var _ PublishResult = (*fakePublishResult)(nil)
