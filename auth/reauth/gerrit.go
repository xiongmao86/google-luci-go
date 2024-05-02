// Copyright 2024 The LUCI Authors.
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

package reauth

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"strings"

	"go.chromium.org/luci/common/api/gerrit"
	"go.chromium.org/luci/common/errors"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
)

// A GitCredAttrs contains attributes per the git credential helper
// protocol relevant for ReAuth.
type GitCredAttrs struct {
	Protocol     string
	Host         string
	Path         string
	Capabilities []string
}

func (a GitCredAttrs) HasAuthtypeCapability() bool {
	for _, v := range a.Capabilities {
		if v == "authtype" {
			return true
		}
	}
	return false
}

// ReadGitCredAttrs reads attributes per the git credential helper protocol.
//
// https://git-scm.com/docs/git-credential#IOFMT
func ReadGitCredAttrs(r io.Reader) (*GitCredAttrs, error) {
	attrs := &GitCredAttrs{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), "=", 2)
		if len(parts) < 2 {
			return nil, errors.Reason("read git credential attributes: invalid line %q", scanner.Text()).Err()
		}
		k, v := parts[0], parts[1]
		switch k {
		case "host":
			attrs.Host = v
		case "path":
			attrs.Path = v
		case "protocol":
			attrs.Protocol = v
		case "capability[]":
			setArrayValue(&attrs.Capabilities, v)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, errors.Annotate(err, "read git credential attributes").Err()
	}
	return attrs, nil
}

// setArrayValue is a helper for setting GitCredAttrs array values.
func setArrayValue(field *[]string, v string) {
	if v == "" {
		*field = nil
	} else {
		*field = append(*field, v)
	}
}

// supportedHosts contains Gerrit hosts that support ReAuth and the "Check Rapt" API.
//
// Used to short circuit checks.
var supportedHosts = map[string]bool{
	"chromium.googlesource.com": true,
}

// NeedsReAuth checks whether the user needs ReAuth to access Gerrit.
//
// The HTTP client should be authenticated with OAuth credentials with
// Gerrit and ReAuth scopes.
func NeedsReAuth(ctx context.Context, c *http.Client, attrs *GitCredAttrs) (bool, error) {
	if !supportedHosts[attrs.Host] {
		return false, nil
	}
	gc, err := gerrit.NewRESTClient(c, attrs.Host, true)
	if err != nil {
		return false, errors.Annotate(err, "needs ReAuth").Err()
	}
	resp, err := gc.CheckRapt(ctx, &gerritpb.CheckRaptRequest{Project: attrs.Path})
	if err != nil {
		return false, errors.Annotate(err, "needs ReAuth").Err()
	}
	return resp.GetRaptRequired(), nil
}
