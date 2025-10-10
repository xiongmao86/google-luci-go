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

package treestatus

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	tspb "go.chromium.org/luci/tree_status/proto/v1"
)

func TestNewClient(t *testing.T) {
	t.Parallel()

	ftt.Run("NewClient", t, func(t *ftt.Test) {
		ctx := context.Background()

		t.Run("uses mocked client from context", func(t *ftt.Test) {
			ctl := gomock.NewController(t)
			defer ctl.Finish()
			mockClient := tspb.NewMockTreeStatusClient(ctl)

			ctx = context.WithValue(ctx, &mockedClientKey, mockClient)
			client, err := NewClient(ctx, "luci-tree-status.appspot.com")

			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, client, should.NotBeNil)
			assert.Loosely(t, client.client, should.Equal(mockClient))
		})
	})
}

func TestGetStatus(t *testing.T) {
	t.Parallel()

	ftt.Run("GetStatus", t, func(t *ftt.Test) {
		ctx := context.Background()
		ctl := gomock.NewController(t)
		defer ctl.Finish()

		mockClient := tspb.NewMockTreeStatusClient(ctl)
		ctx = context.WithValue(ctx, &mockedClientKey, mockClient)

		client, err := NewClient(ctx, "luci-tree-status.appspot.com")
		assert.Loosely(t, err, should.BeNil)

		testTime := time.Date(2025, 10, 10, 12, 0, 0, 0, time.UTC)

		t.Run("gets open tree status successfully", func(t *ftt.Test) {
			mockClient.EXPECT().
				GetStatus(gomock.Any(), &tspb.GetStatusRequest{
					Name: "trees/chromium/status/latest",
				}).
				Return(&tspb.Status{
					CreateUser:   "user@example.com",
					Message:      "Tree is open",
					GeneralState: tspb.GeneralState_OPEN,
					CreateTime:   timestamppb.New(testTime),
				}, nil)

			status, err := client.GetStatus(ctx, "chromium")
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, status, should.NotBeNil)
			assert.Loosely(t, status.CreateUser, should.Equal("user@example.com"))
			assert.Loosely(t, status.Message, should.Equal("Tree is open"))
			assert.Loosely(t, status.TreeState, should.Equal(Open))
			assert.Loosely(t, status.CreateTime, should.Match(testTime))
		})

		t.Run("gets closed tree status successfully", func(t *ftt.Test) {
			mockClient.EXPECT().
				GetStatus(gomock.Any(), &tspb.GetStatusRequest{
					Name: "trees/chromium/status/latest",
				}).
				Return(&tspb.Status{
					CreateUser:         "sheriff@example.com",
					Message:            "Tree is closed (failing tests)",
					GeneralState:       tspb.GeneralState_CLOSED,
					CreateTime:         timestamppb.New(testTime),
					ClosingBuilderName: "linux-rel",
				}, nil)

			status, err := client.GetStatus(ctx, "chromium")
			assert.Loosely(t, err, should.BeNil)
			assert.Loosely(t, status, should.NotBeNil)
			assert.Loosely(t, status.CreateUser, should.Equal("sheriff@example.com"))
			assert.Loosely(t, status.Message, should.Equal("Tree is closed (failing tests)"))
			assert.Loosely(t, status.TreeState, should.Equal(Closed))
			assert.Loosely(t, status.ClosingBuilderName, should.Equal("linux-rel"))
		})

		t.Run("handles error from service", func(t *ftt.Test) {
			mockClient.EXPECT().
				GetStatus(gomock.Any(), gomock.Any()).
				Return(nil, fmt.Errorf("service unavailable"))

			status, err := client.GetStatus(ctx, "chromium")
			assert.Loosely(t, err, should.NotBeNil)
			assert.Loosely(t, status, should.BeNil)
		})
	})
}

func TestCreateStatus(t *testing.T) {
	t.Parallel()

	ftt.Run("CreateStatus", t, func(t *ftt.Test) {
		ctx := context.Background()
		ctl := gomock.NewController(t)
		defer ctl.Finish()

		mockClient := tspb.NewMockTreeStatusClient(ctl)
		ctx = context.WithValue(ctx, &mockedClientKey, mockClient)

		client, err := NewClient(ctx, "luci-tree-status.appspot.com")
		assert.Loosely(t, err, should.BeNil)

		t.Run("creates open status successfully", func(t *ftt.Test) {
			mockClient.EXPECT().
				CreateStatus(gomock.Any(), &tspb.CreateStatusRequest{
					Parent: "trees/chromium/status",
					Status: &tspb.Status{
						GeneralState:       tspb.GeneralState_OPEN,
						Message:            "Tree is open (culprit reverted)",
						ClosingBuilderName: "",
					},
				}).
				Return(&tspb.Status{}, nil)

			status := &Status{
				Message:   "Tree is open (culprit reverted)",
				TreeState: Open,
			}

			err := client.CreateStatus(ctx, "chromium", status)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("creates closed status successfully", func(t *ftt.Test) {
			mockClient.EXPECT().
				CreateStatus(gomock.Any(), &tspb.CreateStatusRequest{
					Parent: "trees/chromium/status",
					Status: &tspb.Status{
						GeneralState:       tspb.GeneralState_CLOSED,
						Message:            "Tree is closed (compile failures)",
						ClosingBuilderName: "linux-rel",
					},
				}).
				Return(&tspb.Status{}, nil)

			status := &Status{
				Message:            "Tree is closed (compile failures)",
				TreeState:          Closed,
				ClosingBuilderName: "linux-rel",
			}

			err := client.CreateStatus(ctx, "chromium", status)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("ignores closing builder name when opening tree", func(t *ftt.Test) {
			mockClient.EXPECT().
				CreateStatus(gomock.Any(), &tspb.CreateStatusRequest{
					Parent: "trees/chromium/status",
					Status: &tspb.Status{
						GeneralState:       tspb.GeneralState_OPEN,
						Message:            "Tree is open",
						ClosingBuilderName: "", // Should be empty even if set in Status
					},
				}).
				Return(&tspb.Status{}, nil)

			status := &Status{
				Message:            "Tree is open",
				TreeState:          Open,
				ClosingBuilderName: "linux-rel", // This should be ignored
			}

			err := client.CreateStatus(ctx, "chromium", status)
			assert.Loosely(t, err, should.BeNil)
		})

		t.Run("handles error from service", func(t *ftt.Test) {
			mockClient.EXPECT().
				CreateStatus(gomock.Any(), gomock.Any()).
				Return(nil, fmt.Errorf("permission denied"))

			status := &Status{
				Message:   "Tree is open",
				TreeState: Open,
			}

			err := client.CreateStatus(ctx, "chromium", status)
			assert.Loosely(t, err, should.NotBeNil)
		})
	})
}
