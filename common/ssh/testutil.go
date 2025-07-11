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
	"context"
	"net"
)

// ProxyDialer is a dialer that proxies requests to a local net.Conn.
//
// This struct implements net.Listener interface, where the upcoming
// requests can be retrieved by calling Accept().
type ProxyDialer struct {
	connections chan net.Conn
}

var _ AgentDialer = (*ProxyDialer)(nil)
var _ net.Listener = (*ProxyDialer)(nil)

func (p ProxyDialer) Dial(ctx context.Context) (AgentConn, error) {
	s, c := net.Pipe()
	p.connections <- s
	return NewAgentConn(c), nil
}

func (p ProxyDialer) Accept() (net.Conn, error) {
	return <-p.connections, nil
}

func (p ProxyDialer) Addr() net.Addr {
	return &net.UnixAddr{
		Name: "test",
		Net:  "unix",
	}
}

func (p ProxyDialer) Close() error {
	return nil
}

func NewProxyDialer() ProxyDialer {
	return ProxyDialer{
		connections: make(chan net.Conn, 1),
	}
}

// FallbackDialer is a dialer that returns a fallback AgentConn.
type FallbackDialer struct{}

var _ AgentDialer = (*FallbackDialer)(nil)

func (_ FallbackDialer) Dial(ctx context.Context) (AgentConn, error) {
	return NewFallbackAgent(), nil
}

func NewFallbackDialer() FallbackDialer {
	return FallbackDialer{}
}
