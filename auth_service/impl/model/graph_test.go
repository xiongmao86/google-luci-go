// Copyright 2021 The LUCI Authors.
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

package model

import (
	"context"
	"testing"

	"go.chromium.org/luci/gae/impl/memory"
	_ "go.chromium.org/luci/gae/service/datastore/crbug1242998safeget"

	. "github.com/smartystreets/goconvey/convey"
)

func TestGraph(t *testing.T) {
	t.Parallel()

	Convey("Testing Graph Build", t, func() {
		ctx := memory.Use(context.Background())

		authGroups := make([]*AuthGroup, 4)

		authGroup0 := testAuthGroup(ctx, "test-auth-group-0", []string{
			"user:a@example.com",
			"user:b@example.com",
		})

		authGroup1 := testAuthGroup(ctx, "test-auth-group-1", []string{
			"user:c@example.com",
		})

		authGroup2 := testAuthGroup(ctx, "test-auth-group-2", []string{})

		nestedAuthGroup0 := testAuthGroup(ctx, "nested-test-auth-group-0", []string{})

		authGroups[0] = authGroup0
		authGroups[1] = authGroup1
		authGroups[2] = authGroup2
		authGroups[3] = nestedAuthGroup0

		graph, err := Build(authGroups)
		So(err, ShouldBeNil)

		expectedGraph := &Graph{
			Nodes: []Node{
				{
					AuthGroup: authGroup0,
					Nested:    append(make([]NodeIndex, 0, 1), 3),
					Parents:   []NodeIndex(nil),
					Index:     0,
				},
				{
					AuthGroup: authGroup1,
					Nested:    []NodeIndex{},
					Parents:   []NodeIndex(nil),
					Index:     1,
				},
				{
					AuthGroup: authGroup2,
					Nested:    []NodeIndex{},
					Parents:   []NodeIndex(nil),
					Index:     2,
				},
				{
					AuthGroup: nestedAuthGroup0,
					Nested:    []NodeIndex{},
					Parents:   append(make([]NodeIndex, 0, 1), 0),
					Index:     3,
				},
			},
			NodesByName: map[string]NodeIndex{
				"test-auth-group-0":        0,
				"test-auth-group-1":        1,
				"test-auth-group-2":        2,
				"nested-test-auth-group-0": 3,
			},
		}

		So(graph, ShouldResemble, expectedGraph)
	})
}
