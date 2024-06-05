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
	Url  string // Should violate Initialisms tip
}

func (s someStruct) GetSomeTaskUrl() string {
	return s.Url
}

// This function is a really important function that fetchses the name of the task that is defined in someStruct. Sure we could just use s.Name directly, but why not make a function out of it! Also this comment should be wayyyyyyyyyyyy too long and produce a tip for us that tells us that this comment is too long.
func (s someStruct) GetSomeTaskName() string { // Should violate Initialisms tip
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
		panic(err)
	}
	return msg.Name, nil
}
