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

package datastore

import (
	"context"
	"encoding/base64"
	"sort"

	"go.chromium.org/luci/common/errors"
	blob "go.chromium.org/luci/gae/service/datastore/internal/protos/blob"
	"google.golang.org/protobuf/proto"
)

// Got to start somewhere
const MultiCursorVersion = "0.0.1"

// Custom cursor with a String function
type MultiCursor struct {
	curs *blob.Cursors
}

// String returns the marshalled Cursors proto encoded in base64
func (c MultiCursor) String() string {
	bytes, _ := proto.Marshal(c.curs)
	return base64.StdEncoding.EncodeToString(bytes)
}

// Apply the cursors to the queries
func ApplyCursors(ctx context.Context, queries []*Query, cursor Cursor) ([]*Query, error) {
	cur_str := cursor.String()
	curs_buf, err := base64.StdEncoding.DecodeString(cur_str)
	if err != nil {
		return nil, errors.Annotate(err, "Failed to decode cursor").Err()
	}
	var curs blob.Cursors
	err = proto.Unmarshal(curs_buf, &curs)
	if err != nil {
		return nil, err
	}
	if len(queries) != len(curs.Cursors) {
		return nil, errors.New("Length mismatch. Cannot apply this cursor to the queries")
	}
	// sorted_order will contain the sorted order for queries
	sorted_order := make([]int, len(queries))
	for idx, _ := range sorted_order {
		sorted_order[idx] = idx
	}
	// Sort queries and store the order in sorted_order
	sort.Slice(sorted_order, func(i, j int) bool {
		return queries[sorted_order[i]].Less(queries[sorted_order[j]])
	})
	// Assign the cursors
	for idx, q_idx := range sorted_order {
		if curs.Cursors[idx] != "" {
			cursor, err := DecodeCursor(ctx, curs.Cursors[idx])
			if err != nil {
				return nil, errors.Annotate(err, "Cannot decode cursor for a query").Err()
			}
			queries[q_idx] = queries[q_idx].Start(cursor)
		}
	}
	// Return the queries in the order recieved
	return queries, nil
}
