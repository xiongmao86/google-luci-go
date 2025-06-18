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

import (
	"strings"

	"go.chromium.org/luci/common/errors"
)

const (
	// ProdXMonScope is an OAuth2 scope required by ProdX Mon API.
	ProdXMonScope = "https://www.googleapis.com/auth/prodxmon"
)

type MetricNamePrefixType string

var (
	MetricNamePrefix = MetricNamePrefixType("/chrome/infra/")
)

func (m MetricNamePrefixType) Set(val string) error {
	if !strings.HasPrefix(val, "/") {
		return errors.Reason("metric names begin with '/'").Err()
	}
	if !strings.HasSuffix(val, "/") {
		return errors.Reason("metric prefixes end with '/'").Err()
	}
	m = MetricNamePrefixType(val)
	return nil
}

func (m MetricNamePrefixType) String() string {
	return string(m)
}
