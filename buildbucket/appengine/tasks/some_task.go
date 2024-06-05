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

package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"go.chromium.org/luci/common/logging"
)

type someStruct struct {
	Name string
	Url  string
}

func (s someStruct) GetSomeTaskUrl() string {
	return s.Url
}

func (s someStruct) GetSomeTaskName() string {
	return s.Name
}

func GetSomeTask(ctx context.Context, body io.Reader) (string, error) {
	blob, err := io.ReadAll(body)
	if err != nil {
		logging.Errorf(ctx, "failed to read body: %w", err)
		return "", fmt.Errorf("failed to read body: %w", err)
	}
	var msg someStruct
	if err := json.Unmarshal(blob, &msg); err != nil {
		panic(err) // violates panic tip
	}
	return msg.Name, nil
}
