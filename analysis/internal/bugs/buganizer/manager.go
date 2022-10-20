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

package buganizer

import (
	"context"

	"go.chromium.org/luci/analysis/internal/bugs"
	"go.chromium.org/luci/analysis/internal/thirdparty/google.golang.org/google/devtools/issuetracker/v1"

	configpb "go.chromium.org/luci/analysis/proto/config"
)

// The maximum number of issues you can get from Buganizer.
// This is set by Buganizer.
const maxPageSize = 500

type BugManager struct {
	client     *issuetracker.Client
	projectCfg *configpb.ProjectConfig
}

func NewIssueTrackerBugManager(client *issuetracker.Client, projectCfg *configpb.ProjectConfig) BugManager {
	return BugManager{
		client:     client,
		projectCfg: projectCfg,
	}
}

func (i *BugManager) Create(ctx context.Context, cluster *bugs.CreateRequest) (string, error) {
	// TODO implement
	panic("Method not implemented")
}

func (i *BugManager) Update(ctx context.Context, bugs []bugs.BugUpdateRequest) ([]bugs.BugUpdateResponse, error) {
	// TODO implement
	panic("Method not implemented")
}

func (i *BugManager) GetMergedInto(ctx context.Context, bug bugs.BugID) (*bugs.BugID, error) {
	// TODO implement
	panic("Method not implemented")
}

func (i *BugManager) UpdateDuplicateSource(ctx context.Context, request bugs.UpdateDuplicateSourceRequest) error {
	// TODO implement
	panic("Method not implemented")
}

func (i *BugManager) UpdateDuplicateDestination(ctx context.Context, destinationBug bugs.BugID) error {
	// TODO implement
	panic("Method not implemented")
}
