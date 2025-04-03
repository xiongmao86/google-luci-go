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

package reauth

import (
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestPluginEncode(t *testing.T) {
	t.Parallel()
	body := struct {
		You string `json:"you"`
	}{
		You: "me",
	}
	got, err := pluginEncode(body)
	if err != nil {
		t.Error(err)
	}
	want := []byte("\x0c\x00\x00\x00" + `{"you":"me"}`)
	assert.That(t, got, should.Match(want))
}

func TestPluginDencode(t *testing.T) {
	t.Parallel()
	d := []byte("\xc6\x00\x00\x00" + `{"type":"sign_helper_reply","code":0,"errorDetail":"","responseData":{"appIdHash":"book","challengeHash":"whatami","keyHandle":"dalian","version":"2","signatureData":"theworld"},"nonexistence":"me"}`)
	got, err := pluginDecode(d)
	if err != nil {
		t.Error(err)
	}
	want := &pluginResponse{
		Type:        "sign_helper_reply",
		Code:        0,
		ErrorDetail: "",
		ResponseData: pluginResponseData{
			AppIDHash:     "book",
			ChallengeHash: "whatami",
			KeyHandle:     "dalian",
			Version:       "2",
			SignatureData: "theworld",
		},
	}
	assert.That(t, got, should.Match(want))
}
