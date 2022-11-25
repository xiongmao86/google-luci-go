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

package chromium

import (
	"context"
)

type MockedChromiumRotationClient struct {
	Data string // Data for MockedChromiumRotationClient to return
}

func (client *MockedChromiumRotationClient) sendRequest(ctx context.Context) (string, error) {
	return client.Data, nil
}

func MockedChromiumRotationClientContext(c context.Context, data string) context.Context {
	return context.WithValue(c, MockedChromiumRotationClientKey, &MockedChromiumRotationClient{
		Data: data,
	})
}
