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

package host

import (
	"path/filepath"
	"strings"

	"go.chromium.org/luci/common/system/environ"
	"go.chromium.org/luci/logdog/client/butlerlib/bootstrap"
	"go.chromium.org/luci/logdog/common/types"

	"go.chromium.org/luci/luciexe/host/buildmerge"
)

func newLogdogFromEnv(env environ.Env) buildmerge.Logdog {
	// TODO(iannucci): This sort of coupling with the environment variables and
	// their interpretation is pretty bad. This should be fixed so that URL
	// generation is an RPC to Butler instead of string assembly by the user.
	host := env.GetEmpty(bootstrap.EnvCoordinatorHost)
	if strings.HasPrefix(host, "file://") {
		if !strings.HasSuffix(host, "/") {
			host += "/"
		}
		return &fileBasedLogdog{
			urlPrefix: host,
		}
	}

	return &remoteLogdog{
		host:    host,
		project: env.GetEmpty(bootstrap.EnvStreamProject),
		prefix:  types.StreamName(env.GetEmpty(bootstrap.EnvStreamPrefix)).AsPathPrefix(""),
	}
}

type fileBasedLogdog struct {
	urlPrefix string
}

// CalcURLs implements `buildmerge.Logdog` interface.
func (f *fileBasedLogdog) CalcURLs(namespaceSlash, streamName types.StreamName) (url, viewURL string) {
	fullStreamName := string(namespaceSlash + streamName)
	url = f.urlPrefix + filepath.ToSlash(fullStreamName)
	// TODO(iannucci): actually implement strict types.StreamName -> (url,
	// filesystem) mapping. Currently ':' is a permitted character, which is
	// not legal on Windows file systems. Fortunately stream names must begin
	// with an alnum character, so "." and ".." are illegal stream names.
	viewURL = filepath.FromSlash(f.urlPrefix) + filepath.FromSlash(fullStreamName)
	return url, viewURL
}

func (f *fileBasedLogdog) IsAbsoluteURL(url string) bool {
	return strings.HasPrefix(url, "file://")
}

type remoteLogdog struct {
	host    string
	project string
	prefix  types.StreamPath
}

// CalcURLs implements `buildmerge.Logdog` interface.
func (r *remoteLogdog) CalcURLs(namespaceSlash, streamName types.StreamName) (url, viewURL string) {
	sa := &types.StreamAddr{
		Host:    r.host,
		Project: r.project,
		Path:    r.prefix.Append(string(namespaceSlash)).Append(string(streamName)),
	}
	return sa.URL().String(), sa.ViewURL().String()
}

// IsAbsoluteURL implements `buildmerge.Logdog` interface.
func (r *remoteLogdog) IsAbsoluteURL(url string) bool {
	_, err := types.ParseURL(url)
	return err == nil
}
