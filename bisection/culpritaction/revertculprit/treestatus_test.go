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

package revertculprit

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/bisection/internal/treestatus"
	"go.chromium.org/luci/bisection/model"
	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/bisection/util/testutil"
	tspb "go.chromium.org/luci/tree_status/proto/v1"
)

func TestIsCulpritTreeCloser(t *testing.T) {
	t.Parallel()

	ftt.Run("isCulpritTreeCloser", t, func(t *ftt.Test) {
		ctx := memory.Use(context.Background())
		testutil.UpdateIndices(ctx)

		t.Run("returns true when culprit is a tree closer", func(t *ftt.Test) {
			// Create a CompileFailureAnalysis that is a tree closer
			cfa := &model.CompileFailureAnalysis{
				Id:           100,
				IsTreeCloser: true,
			}
			assert.Loosely(t, datastore.Put(ctx, cfa), should.BeNil)

			genaiAnalysis := &model.CompileGenAIAnalysis{
				ParentAnalysis: datastore.KeyForObj(ctx, cfa),
			}
			assert.Loosely(t, datastore.Put(ctx, genaiAnalysis), should.BeNil)

			suspect := &model.Suspect{
				Id:             1,
				Type:           model.SuspectType_GenAI,
				ParentAnalysis: datastore.KeyForObj(ctx, genaiAnalysis),
				GitilesCommit: buildbucketpb.GitilesCommit{
					Id: "abc123",
				},
				AnalysisType: pb.AnalysisType_COMPILE_FAILURE_ANALYSIS,
			}
			assert.Loosely(t, datastore.Put(ctx, suspect), should.BeNil)
			datastore.GetTestable(ctx).CatchupIndexes()

			isTreeCloser, err := isCulpritTreeCloser(ctx, suspect)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, isTreeCloser, should.BeTrue)
		})

		t.Run("returns false when culprit is not a tree closer", func(t *ftt.Test) {
			cfa := &model.CompileFailureAnalysis{
				Id:           200,
				IsTreeCloser: false,
			}
			assert.Loosely(t, datastore.Put(ctx, cfa), should.BeNil)

			genaiAnalysis := &model.CompileGenAIAnalysis{
				ParentAnalysis: datastore.KeyForObj(ctx, cfa),
			}
			assert.Loosely(t, datastore.Put(ctx, genaiAnalysis), should.BeNil)

			suspect := &model.Suspect{
				Id:             2,
				Type:           model.SuspectType_GenAI,
				ParentAnalysis: datastore.KeyForObj(ctx, genaiAnalysis),
				GitilesCommit: buildbucketpb.GitilesCommit{
					Id: "def456",
				},
				AnalysisType: pb.AnalysisType_COMPILE_FAILURE_ANALYSIS,
			}
			assert.Loosely(t, datastore.Put(ctx, suspect), should.BeNil)
			datastore.GetTestable(ctx).CatchupIndexes()

			isTreeCloser, err := isCulpritTreeCloser(ctx, suspect)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, isTreeCloser, should.BeFalse)
		})

		t.Run("returns true when any analysis with same commit is tree closer", func(t *ftt.Test) {
			// Create two analyses - one is tree closer, one is not
			cfa1 := &model.CompileFailureAnalysis{
				Id:           300,
				IsTreeCloser: false,
			}
			assert.Loosely(t, datastore.Put(ctx, cfa1), should.BeNil)

			cfa2 := &model.CompileFailureAnalysis{
				Id:           301,
				IsTreeCloser: true,
			}
			assert.Loosely(t, datastore.Put(ctx, cfa2), should.BeNil)

			genaiAnalysis1 := &model.CompileGenAIAnalysis{
				ParentAnalysis: datastore.KeyForObj(ctx, cfa1),
			}
			assert.Loosely(t, datastore.Put(ctx, genaiAnalysis1), should.BeNil)

			genaiAnalysis2 := &model.CompileGenAIAnalysis{
				ParentAnalysis: datastore.KeyForObj(ctx, cfa2),
			}
			assert.Loosely(t, datastore.Put(ctx, genaiAnalysis2), should.BeNil)

			// Create two suspects with same commit ID
			suspect1 := &model.Suspect{
				Id:             3,
				Type:           model.SuspectType_GenAI,
				ParentAnalysis: datastore.KeyForObj(ctx, genaiAnalysis1),
				GitilesCommit: buildbucketpb.GitilesCommit{
					Id: "shared789",
				},
				AnalysisType: pb.AnalysisType_COMPILE_FAILURE_ANALYSIS,
			}
			assert.Loosely(t, datastore.Put(ctx, suspect1), should.BeNil)

			suspect2 := &model.Suspect{
				Id:             4,
				Type:           model.SuspectType_GenAI,
				ParentAnalysis: datastore.KeyForObj(ctx, genaiAnalysis2),
				GitilesCommit: buildbucketpb.GitilesCommit{
					Id: "shared789",
				},
				AnalysisType: pb.AnalysisType_COMPILE_FAILURE_ANALYSIS,
			}
			assert.Loosely(t, datastore.Put(ctx, suspect2), should.BeNil)
			datastore.GetTestable(ctx).CatchupIndexes()

			// Should return true because one of the analyses is a tree closer
			isTreeCloser, err := isCulpritTreeCloser(ctx, suspect1)
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, isTreeCloser, should.BeTrue)
		})
	})
}

func TestReopenTreeStatus(t *testing.T) {
	t.Parallel()

	ftt.Run("reopenTreeStatus", t, func(t *ftt.Test) {
		ctx := memory.Use(context.Background())
		testutil.UpdateIndices(ctx)

		ctl := gomock.NewController(t)
		defer ctl.Finish()

		mockTreeStatusClient := tspb.NewMockTreeStatusClient(ctl)
		ctx = treestatus.UseMockedClient(ctx, mockTreeStatusClient)

		treeName := "chromium"
		treeStatusHost := "luci-tree-status.appspot.com"

		t.Run("successfully reopens tree when closed and culprit is tree closer", func(t *ftt.Test) {
			cfa := &model.CompileFailureAnalysis{
				Id:           500,
				IsTreeCloser: true,
			}
			assert.Loosely(t, datastore.Put(ctx, cfa), should.BeNil)

			genaiAnalysis := &model.CompileGenAIAnalysis{
				ParentAnalysis: datastore.KeyForObj(ctx, cfa),
			}
			assert.Loosely(t, datastore.Put(ctx, genaiAnalysis), should.BeNil)

			culprit := &model.Suspect{
				Id:             10,
				Type:           model.SuspectType_GenAI,
				ParentAnalysis: datastore.KeyForObj(ctx, genaiAnalysis),
				GitilesCommit: buildbucketpb.GitilesCommit{
					Id: "culprit123",
				},
				ReviewUrl:    "https://chromium-review.googlesource.com/c/123456",
				AnalysisType: pb.AnalysisType_COMPILE_FAILURE_ANALYSIS,
			}
			assert.Loosely(t, datastore.Put(ctx, culprit), should.BeNil)
			datastore.GetTestable(ctx).CatchupIndexes()

			mockTreeStatusClient.EXPECT().
				GetStatus(gomock.Any(), &tspb.GetStatusRequest{
					Name: "trees/chromium/status/latest",
				}).
				Return(&tspb.Status{
					GeneralState: tspb.GeneralState_CLOSED,
					Message:      "Tree is closed",
				}, nil)

			mockTreeStatusClient.EXPECT().
				CreateStatus(gomock.Any(), gomock.Any()).
				Return(&tspb.Status{}, nil)

			err := reopenTreeStatus(ctx, treeName, treeStatusHost, culprit)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("does nothing when tree is already open", func(t *ftt.Test) {
			culprit := &model.Suspect{
				Id: 11,
				GitilesCommit: buildbucketpb.GitilesCommit{
					Id: "culprit456",
				},
			}

			mockTreeStatusClient.EXPECT().
				GetStatus(gomock.Any(), &tspb.GetStatusRequest{
					Name: "trees/chromium/status/latest",
				}).
				Return(&tspb.Status{
					GeneralState: tspb.GeneralState_OPEN,
				}, nil)

			err := reopenTreeStatus(ctx, treeName, treeStatusHost, culprit)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("does nothing when culprit is not tree closer", func(t *ftt.Test) {
			cfa := &model.CompileFailureAnalysis{
				Id:           600,
				IsTreeCloser: false,
			}
			assert.Loosely(t, datastore.Put(ctx, cfa), should.BeNil)

			genaiAnalysis := &model.CompileGenAIAnalysis{
				ParentAnalysis: datastore.KeyForObj(ctx, cfa),
			}
			assert.Loosely(t, datastore.Put(ctx, genaiAnalysis), should.BeNil)

			culprit := &model.Suspect{
				Id:             12,
				Type:           model.SuspectType_GenAI,
				ParentAnalysis: datastore.KeyForObj(ctx, genaiAnalysis),
				GitilesCommit: buildbucketpb.GitilesCommit{
					Id: "culprit789",
				},
				AnalysisType: pb.AnalysisType_COMPILE_FAILURE_ANALYSIS,
			}
			assert.Loosely(t, datastore.Put(ctx, culprit), should.BeNil)
			datastore.GetTestable(ctx).CatchupIndexes()

			mockTreeStatusClient.EXPECT().
				GetStatus(gomock.Any(), &tspb.GetStatusRequest{
					Name: "trees/chromium/status/latest",
				}).
				Return(&tspb.Status{
					GeneralState: tspb.GeneralState_CLOSED,
				}, nil)

			err := reopenTreeStatus(ctx, treeName, treeStatusHost, culprit)
			assert.Loosely(t, err, should.BeNil)
		})
	})
}
