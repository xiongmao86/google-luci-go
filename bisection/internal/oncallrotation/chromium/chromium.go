// Copyright 2022 The LUCI Authors.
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

// Package chromium contains the logic to query for the Chromium on-call rotation
package chromium

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"go.chromium.org/luci/bisection/util"

	"go.chromium.org/luci/common/errors"
)

var MockedChromiumRotationClientKey = "mocked chrome-ops-rotation-proxy client"

type chromiumRotation struct {
	Emails           []string `json:"emails"`
	UpdatedTimestamp int64    `json:"updated_unix_timestamp"`
}

func GetOnCallRotation(ctx context.Context) ([]string, error) {
	client := GetClient(ctx)

	data, err := client.sendRequest(ctx)
	if err != nil {
		return nil, errors.Annotate(err,
			"error when querying for on-call rotation").Err()
	}

	res := &chromiumRotation{}
	if err = json.Unmarshal([]byte(data), res); err != nil {
		return nil, errors.Annotate(err,
			"failed to unmarshal rotation response (data = %s)", data).Err()
	}

	return res.Emails, nil
}

func GetClient(c context.Context) Client {
	if mockClient, ok := c.Value(MockedChromiumRotationClientKey).(*MockedChromiumRotationClient); ok {
		return mockClient
	}

	return &ChromiumRotationClient{}
}

// This interface is for testing purposes
type Client interface {
	sendRequest(ctx context.Context) (string, error)
}

type ChromiumRotationClient struct{}

func (client *ChromiumRotationClient) sendRequest(ctx context.Context) (string, error) {
	url := "https://chrome-ops-rotation-proxy.appspot.com/current/oncallator:chrome-build-sheriff"
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", errors.Annotate(err,
			"failed to make request when getting on-call rotation").Err()
	}

	// Get the on-call rotation (timeout of 30s)
	return util.SendHttpRequest(ctx, req, 30*time.Second)
}
