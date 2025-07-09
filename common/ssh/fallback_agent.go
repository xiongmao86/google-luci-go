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

package ssh

import (
	"net"
	"sync"
)

// fallbackAgent acts as an SSH agent that always fails the request with
// AgentFailure.
//
// This implements AgentConn interface, and can be used when SSH_AUTH_SOCK
// isn't set.
type fallbackAgent struct {
	mu     sync.Mutex
	closed bool
}

var _ AgentConn = (*fallbackAgent)(nil)

// Read always returns a message with code AgentFailure.
func (c *fallbackAgent) Read() (*AgentMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, net.ErrClosed
	}
	return &AgentMessage{Code: AgentFailure}, nil
}

// Write is a no-op.
func (c *fallbackAgent) Write(msg AgentMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	return nil
}

func (c *fallbackAgent) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return nil
}

func (c *fallbackAgent) RemoteAddr() net.Addr {
	return nil
}

func newFallbackAgent() *fallbackAgent {
	return &fallbackAgent{}
}
