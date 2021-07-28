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

package buildmerge

import (
	"net/url"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/logdog/common/types"
)

type logURLs struct {
	logURL, viewURL string
}

// absolutize generates absolute log urls if given logURL is relative.
//
// Returns error if the provided urls are invalid.
func (urls *logURLs) absolutize(ns types.StreamName, calcFn CalcURLFn) error {
	switch parsedURL, err := url.Parse(urls.logURL); {
	case err != nil:
		return errors.Annotate(err, "bad log url %q", urls.logURL).Err()
	case parsedURL.Scheme != "":
		switch parsedViewURL, verr := url.Parse(urls.viewURL); {
		case verr != nil:
			return errors.Annotate(verr, "bad view url %q", urls.viewURL).Err()
		case parsedViewURL.Scheme == "":
			return errors.Reason("expected absolute view url, got %q", urls.viewURL).Err()
		}
		// both are absolute urls already.
		return nil
	default:
		stream := types.StreamName(urls.logURL)
		if serr := stream.Validate(); serr != nil {
			return errors.Annotate(serr, "bad log url %q", urls.logURL).Err()
		}
		urls.logURL, urls.viewURL = calcFn(ns, stream)
		return nil
	}
}
