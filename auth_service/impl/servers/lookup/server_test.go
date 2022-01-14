package lookup

import (
	"context"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"
)

func TestLookupServer(t *testing.T) {
	t.Parallel()
	srv := Server{}

	createdTime := time.Date(2021, time.August, 16, 15, 20, 0, 0, time.UTC)

	Convey("GetSubgraph RPC call", t, func() {

		ctx := memory.Use(context.Background())
		So(datastore.Put(ctx,
			&model.AuthGroup{
				ID:     "z-test-group",
				Parent: model.RootKey(ctx),
				Members: []string{
					"user:m1@example.com",
					"user:m2@example.com",
				},
				Globs: []string{
					"user:*@example.com",
				},
				Nested: []string{
					"group/tester",
				},
				Description: "This is a test group.",
				Owners:      "testers",
				CreatedTS:   createdTime,
				CreatedBy:   "user:test-user-1@example.com",
			},
			&model.AuthGroup{
				ID:     "test-group-2",
				Parent: model.RootKey(ctx),
				Members: []string{
					"user:test-user-2",
				},
				Globs: []string{
					"test-user-2@example.com",
				},
				Nested: []string{
					"group/test-group",
				},
				Description: "This is another test group.",
				Owners:      "test-group",
				CreatedTS:   createdTime,
				CreatedBy:   "user:test-user-2@example.com",
			},
			&model.AuthGroup{
				ID:      "test-group-3",
				Parent:  model.RootKey(ctx),
				Members: []string{},
				Globs:   []string{},
				Nested: []string{
					"group/tester",
				},
				Description: "This is yet another test group.",
				Owners:      "testers",
				CreatedTS:   createdTime,
				CreatedBy:   "user:test-user-1@example.com",
			}), ShouldBeNil)

		request := rpcpb.GetSubgraphRequest{
			Principal: "user:m1@example.com",
		}

		resp, err := srv.GetSubgraph(ctx, &request)

		if _, err := srv.GetSubgraph(ctx, &request); err != nil {

		}

		So(err, ShouldBeNil)
		So(resp, ShouldBeNil)
	})
}
