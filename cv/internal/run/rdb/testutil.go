// Copyright 2023 The LUCI Authors.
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

package rdb

import (
	"context"
	"time"

	"github.com/golang/mock/gomock"

	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	bbutil "go.chromium.org/luci/buildbucket/protoutil"

	"go.chromium.org/luci/common/proto"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"

	"go.chromium.org/luci/gae/service/datastore"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/changelist"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg/prjcfgtest"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

type MockClient struct {
	Client *rdbpb.MockRecorderClient
	Ctx    context.Context
}

func NewMockedClient(ctx context.Context, ctl *gomock.Controller) *MockClient {
	mockClient := rdbpb.NewMockRecorderClient(ctl)
	return &MockClient{
		Client: mockClient,
		// This is set in context so that when we test NewClient(), the key
		// can be checked and the mock client is returned.
		Ctx: context.WithValue(ctx, &mockRecorderClientKey, mockClient),
	}
}

func (mc *MockClient) MarkInvocationSubmitted(req *rdbpb.MarkInvocationSubmittedRequest, err error) {
	mc.Client.EXPECT().MarkInvocationSubmitted(gomock.Any(), proto.MatcherEqual(req)).AnyTimes().Return(&emptypb.Empty{}, err)
}

func createTestProjectCfg(ctx context.Context, plainBuilder *buildbucketpb.BuilderID, lProject string, epoch time.Time) {
	cfg := &cfgpb.Config{
		ConfigGroups: []*cfgpb.ConfigGroup{
			{
				Name: "main",
				Verifiers: &cfgpb.Verifiers{
					Tryjob: &cfgpb.Verifiers_Tryjob{
						Builders: []*cfgpb.Verifiers_Tryjob_Builder{
							{
								Name: bbutil.FormatBuilderID(plainBuilder),
							},
						},
					},
				},
			},
		},
	}
	prjcfgtest.Create(ctx, lProject, cfg)
}

func createTestCL(ctx context.Context, runID common.RunID, lProject string, epoch time.Time) (*run.RunCL, error) {
	const (
		gHost         = "foo-review.googlesource.com"
		gRepo         = "test/repo"
		gRef          = "refs/head/main"
		gChange       = 101
		gPatchset     = 47
		gEquiPatchset = 42
	)

	cl := &run.RunCL{
		ID:         gChange + 1000,
		Run:        datastore.MakeKey(ctx, common.RunKind, string(runID)),
		ExternalID: changelist.MustGobID(gHost, gChange),
		Detail: &changelist.Snapshot{
			LuciProject:           lProject,
			Patchset:              gPatchset,
			MinEquivalentPatchset: gEquiPatchset,
			Kind: &changelist.Snapshot_Gerrit{
				Gerrit: &changelist.Gerrit{
					Host: gHost,
					Info: &gerritpb.ChangeInfo{
						Number:  gChange,
						Project: gRepo,
						Ref:     gRef,
						Owner: &gerritpb.AccountInfo{
							Name:  "Foo Bar",
							Email: "foobar@example.com",
						},
					},
				},
			},
		},
		Trigger: &run.Trigger{Time: timestamppb.New(epoch)},
	}
	return cl, datastore.Put(ctx, cl)
}

func createTestRun(ctx context.Context, plainBuilder *buildbucketpb.BuilderID, runID common.RunID, lProject, bbHost string, epoch time.Time, clID common.CLID, buildID int64) (*run.Run, error) {
	r := &run.Run{
		ID:            common.RunID(runID),
		Status:        run.Status_SUCCEEDED,
		ConfigGroupID: prjcfgtest.MustExist(ctx, lProject).ConfigGroupIDs[0],
		CreateTime:    epoch,
		StartTime:     epoch.Add(time.Minute * 2),
		EndTime:       epoch.Add(time.Minute * 25),
		CLs:           common.CLIDs{clID},
		Mode:          run.FullRun,
		Submission: &run.Submission{
			Cls:          []int64{int64(clID)},
			SubmittedCls: []int64{int64(clID)},
		},
		Tryjobs: &run.Tryjobs{
			State: &tryjob.ExecutionState{
				Requirement: &tryjob.Requirement{
					Definitions: []*tryjob.Definition{
						{
							Backend: &tryjob.Definition_Buildbucket_{
								Buildbucket: &tryjob.Definition_Buildbucket{
									Host:    bbHost,
									Builder: plainBuilder,
								},
							},
							Critical: true,
						},
					},
				},
				Executions: []*tryjob.ExecutionState_Execution{
					{
						Attempts: []*tryjob.ExecutionState_Execution_Attempt{
							{
								ExternalId: string(tryjob.MustBuildbucketID(bbHost, buildID)),
								Status:     tryjob.Status_ENDED,
								Reused:     true,
							},
						},
					},
				},
				Status: tryjob.ExecutionState_SUCCEEDED,
			},
		},
	}

	return r, datastore.Put(ctx, r)
}
