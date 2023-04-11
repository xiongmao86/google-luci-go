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

// Package datastore contains APIs to handle datastore queries
package datastore

import (
	"context"
	"encoding/base64"
	"sort"

	"go.chromium.org/luci/common/errors"
	multicursor "go.chromium.org/luci/gae/service/datastore/internal/protos/multicursor"
	"google.golang.org/protobuf/proto"
)

// MultiCursorVersion stores the proto version for multicursor.Cursors
const MultiCursorVersion = 0

// MultiCursor is a custom cursor with a String function
type MultiCursor struct {
	curs *multicursor.Cursors
}

// String returns the marshalled Cursors proto encoded in base64
func (c MultiCursor) String() string {
	bytes, _ := proto.Marshal(c.curs)
	return base64.StdEncoding.EncodeToString(bytes)
}

// ApplyCursors applies the cursors to the queries and returns the new list of queries
func ApplyCursors(ctx context.Context, queries []*Query, cursor Cursor) ([]*Query, error) {
	curStr := cursor.String()
	cursBuf, err := base64.StdEncoding.DecodeString(curStr)
	if err != nil {
		return nil, errors.Annotate(err, "Failed to decode cursor").Err()
	}
	var curs multicursor.Cursors
	err = proto.Unmarshal(cursBuf, &curs)
	if err != nil {
		return nil, err
	}
	if len(queries) != len(curs.Cursors) {
		return nil, errors.New("Length mismatch. Cannot apply this cursor to the queries")
	}
	// sortedOrder will contain the sorted order for queries. This allows
	// for updating the queries in order.
	sortedOrder := make([]int, len(queries))
	for idx := range sortedOrder {
		sortedOrder[idx] = idx
	}
	// Sort queries and store the order in sortedOrder
	sort.Slice(sortedOrder, func(i, j int) bool {
		return queries[sortedOrder[i]].Less(queries[sortedOrder[j]])
	})
	// Assign the cursors in sorted order
	for idx, qIdx := range sortedOrder {
		if curs.Cursors[idx] != "" {
			cursor, err := DecodeCursor(ctx, curs.Cursors[idx])
			if err != nil {
				return nil, errors.Annotate(err, "Cannot decode cursor for a query").Err()
			}
			queries[qIdx] = queries[qIdx].Start(cursor)
		}
	}
	// Return the queries in the order recieved
	return queries, nil
}
