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

// Package proxy contains some helpers for implementing CIPD proxy.
package proxy

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"go.chromium.org/luci/common/errors"
)

// ProxyAddr is the resolved address of the proxy server.
type ProxyAddr struct {
	Network string // e.g. "unix"
	Address string // e.g. the absolute path to the socket
}

// NewProxyTransport creates a round tripper that always connects to the given
// proxy address.
//
// Also returns the resolved address of the proxy for e.g. logging it.
func NewProxyTransport(proxyURL string) (http.RoundTripper, ProxyAddr, error) {
	parsed, err := url.Parse(proxyURL)
	if err != nil {
		return nil, ProxyAddr{}, errors.Annotate(err, "malformed URL").Err()
	}
	if parsed.Scheme != "unix" {
		return nil, ProxyAddr{}, errors.Reason("only unix:// scheme is supported").Err()
	}
	if parsed.Path == "" {
		return nil, ProxyAddr{}, errors.Reason("no path in the URL").Err()
	}
	if parsed.Path[0] != '/' {
		return nil, ProxyAddr{}, errors.Reason("unexpected path format in the URL").Err()
	}

	socketPath := ""
	switch {
	case parsed.Host == "":
		// This is an URL that looks like "unix:///some/abs/path". Verify this is
		// indeed an absolute path.
		socketPath = filepath.Clean(parsed.Path)
	case parsed.Host == ".":
		// This is an URL that looks like "unix://./rel/path". Interpret it as a
		// relative path (chop initial `/` from parsed.Path otherwise it will be
		// interpreted as an absolute path).
		var err error
		socketPath, err = filepath.Abs(filepath.FromSlash(parsed.Path[1:]))
		if err != nil {
			return nil, ProxyAddr{}, errors.Reason("unrecognized path syntax").Err()
		}
	default:
		return nil, ProxyAddr{}, errors.Reason("unexpected host in the URL").Err()
	}

	proxyAddr := ProxyAddr{
		Network: "unix",
		Address: socketPath,
	}

	dialer := &net.Dialer{Timeout: 15 * time.Second}

	return &http.Transport{
		DialContext: func(ctx context.Context, network string, addr string) (net.Conn, error) {
			// Network is always "tcp" (it is hardcoded in http.Transport code). it is
			// unlikely to change. We'll ignore it and use "unix" instead.
			_ = network
			// This is the TCP address the client is attempting to connect to (before
			// DNS resolution). Being an HTTP client, it will also put this into
			// the `Host` header, which the proxy will read. So we can totally ignore
			// `addr` and just rely on the `Host` header to identify the target of
			// the call.
			_ = addr
			// Dial the proxy to send it the request.
			return dialer.DialContext(ctx, proxyAddr.Network, proxyAddr.Address)
		},
		DialTLSContext: func(ctx context.Context, network string, addr string) (net.Conn, error) {
			return nil, errors.Reason("TLS to the CIPD proxy is not supported").Err()
		},
		// Disable compression as it just wastes CPU on the localhost.
		DisableCompression: true,
		// Same.
		DisableKeepAlives: true,
		// These are defaults from http.DefaultTransport.
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}, proxyAddr, nil
}
