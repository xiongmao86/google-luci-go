// Copyright 2015 The LUCI Authors.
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

package monitor

import "sync"

const (
	// ProdXMonScope is an OAuth2 scope required by ProdX Mon API.
	ProdXMonScope = "https://www.googleapis.com/auth/prodxmon"
)

// MetricPrefix is a cmdline flag that can only be set once
type MetricPrefix struct {
	once   sync.Once
	prefix string
	isSet  bool
}

var (
	// MetricNamePrefix is the prefix for all tsmon metrics.
	MetricNamePrefix = MetricPrefix{
		prefix: "/chrome/infra/",
		isSet:  false,
	}
)

// Set sets the value for the flag once. All subsequent calls are nop
func (m *MetricPrefix) Set(val string) error {
	m.once.Do(func() {
		m.prefix = val
		m.isSet = true
	})
	return nil
}

// String returns the prefix that is set or default prefix
func (m *MetricPrefix) String() string {
	if m.prefix == "" {
		return "/chrome/infra/"
	}
	return m.prefix
}

// IsSet helps determine if the flag is set from cmdline
func (m *MetricPrefix) IsSet() bool {
	return m.isSet
}
