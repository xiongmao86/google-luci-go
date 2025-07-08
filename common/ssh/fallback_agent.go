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

type fallbackAgent struct {
	mu     sync.Mutex
	closed bool
}

// ReadMessage always returns AgentFailure.
func (c *fallbackAgent) ReadMessage() (AgentMessageCode, []byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return AgentFailure, nil, net.ErrClosed
	}
	return AgentFailure, nil, nil
}

// WriteMessage is a no-op.
func (c *fallbackAgent) WriteMessage(code AgentMessageCode, bytes []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	return nil
}

// WriteMessageStruct is a no-op.
func (c *fallbackAgent) WriteMessageStruct(code AgentMessageCode, req interface{}) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	return nil
}

// Close is a no-op.
func (c *fallbackAgent) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
}

// Addr returns nil.
func (c *fallbackAgent) Addr() net.Addr {
	return nil
}

// NewFallbackAgent returns a fallback agent that discards messages and always
func NewFallbackAgent() AgentChannel {
	return &fallbackAgent{}
}
