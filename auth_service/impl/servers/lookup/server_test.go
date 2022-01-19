package lookup

import (
	"context"
	"testing"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/auth_service/impl/model/graph"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	. "github.com/smartystreets/goconvey/convey"
)

func TestLookupServer(t *testing.T) {
	t.Parallel()
	srv := Server{}

	Convey("GetSubgraph RPC call", t, func() {
		const (
			// Graph stuff
			identity = string(graph.Identity)
			glob     = string(graph.Glob)
			group    = string(graph.Group)
			in       = "IN"
			owns     = "OWNS"

			// Identities, groups, globs
			owningGroup = "owning-group"
			nestedGroup = "nested-group"
			soloGroup   = "solo-group"
			testUser0   = "user:m0@example.com"
			testUser1   = "user:m1@example.com"
			testUser2   = "user:t2@example.com"
			testGlob0   = "user:m*@example.com"
			testGlob1   = "user:t2*"
		)

		ctx := memory.Use(context.Background())
		So(datastore.Put(ctx,
			&model.AuthGroup{
				ID:     owningGroup,
				Parent: model.RootKey(ctx),
				Members: []string{
					testUser0,
					testUser1,
				},
				Nested: []string{
					nestedGroup,
				},
			},
			&model.AuthGroup{
				ID:     soloGroup,
				Parent: model.RootKey(ctx),
				Globs: []string{
					testGlob1,
				},
			},
			&model.AuthGroup{
				ID:     nestedGroup,
				Parent: model.RootKey(ctx),
				Members: []string{
					testUser2,
				},
				Globs: []string{
					testGlob0,
					testGlob1,
				},
				Owners: owningGroup,
			}), ShouldBeNil)

		Convey("Identity principal", func() {
			request := &rpcpb.GetSubgraphRequest{
				Principal: testUser0,
			}

			actualSubgraph, err := srv.GetSubgraph(ctx, request)
			So(err, ShouldBeNil)

			expectedSubgraph := &rpcpb.Subgraph{
				Nodes: []*rpcpb.Node{
					{ // 0
						Edges: map[string]*rpcpb.EdgeList{
							in: {
								Edges: []int32{1, 3},
							},
						},
						Kind:  identity,
						Value: testUser0,
					},
					{ // 1
						Edges: map[string]*rpcpb.EdgeList{
							in: {
								Edges: []int32{2},
							},
						},
						Kind:  glob,
						Value: testGlob0,
					},
					{ // 2
						Edges: map[string]*rpcpb.EdgeList{
							in: {
								Edges: []int32{3},
							},
						},
						Kind:  group,
						Value: nestedGroup,
					},
					{ // 3
						Edges: map[string]*rpcpb.EdgeList{
							owns: {
								Edges: []int32{2},
							},
						},
						Kind:  group,
						Value: owningGroup,
					},
				},
			}

			So(actualSubgraph, ShouldResemble, expectedSubgraph)
		})

		Convey("Group principal", func() {
			request := rpcpb.GetSubgraphRequest{
				Principal: owningGroup,
			}

			actualSubgraph, err := srv.GetSubgraph(ctx, &request)
			So(err, ShouldBeNil)

			expectedSubgraph := &rpcpb.Subgraph{
				Nodes: []*rpcpb.Node{
					{ // 0
						Edges: map[string]*rpcpb.EdgeList{
							owns: {
								Edges: []int32{1},
							},
						},
						Kind:  group,
						Value: owningGroup,
					},
					{ // 1
						Edges: map[string]*rpcpb.EdgeList{
							in: {
								Edges: []int32{0},
							},
						},
						Kind:  group,
						Value: nestedGroup,
					},
				},
			}

			So(actualSubgraph, ShouldResemble, expectedSubgraph)

		})

		Convey("Glob principal", func() {
			request := rpcpb.GetSubgraphRequest{
				Principal: testGlob1,
			}

			actualSubgraph, err := srv.GetSubgraph(ctx, &request)
			So(err, ShouldBeNil)

			expectedSubgraph := &rpcpb.Subgraph{
				Nodes: []*rpcpb.Node{
					{ // 0
						Edges: map[string]*rpcpb.EdgeList{
							in: {
								Edges: []int32{1, 3},
							},
						},
						Kind:  glob,
						Value: testGlob1,
					},
					{ // 1
						Edges: map[string]*rpcpb.EdgeList{
							in: {
								Edges: []int32{2},
							},
						},
						Kind:  group,
						Value: nestedGroup,
					},
					{ // 2
						Edges: map[string]*rpcpb.EdgeList{
							owns: {
								Edges: []int32{1},
							},
						},
						Kind:  group,
						Value: owningGroup,
					},
					{ // 3
						Edges: map[string]*rpcpb.EdgeList{},
						Kind:  group,
						Value: soloGroup,
					},
				},
			}

			So(actualSubgraph, ShouldResemble, expectedSubgraph)
		})

	})
}
