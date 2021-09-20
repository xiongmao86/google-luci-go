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

// Package example demonstrates how to use pagination package with Datastore
// cursors.
package example

import (
	"context"

	"go.chromium.org/luci/common/errors"
	examplespb "go.chromium.org/luci/common/proto/examples"
	"go.chromium.org/luci/common/proto/pagination"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/appstatus"
)

type Entity struct {
	ID    int    `gae:"$id"`
	Value string `gae:",noindex"`
}

// canRead returns true if the entity can be read by the calling user.
func (e *Entity) canRead(ctx context.Context) bool {
	return e.ID%2 == 0
}

const (
	defaultPageSize = 2
	maxPageSize     = 4
)

func ListEntities(ctx context.Context, req *examplespb.ListRequest) (resp *examplespb.ListResponse, err error) {
	defer func() { err = appstatus.GRPCifyAndLog(ctx, err) }()

	const paginationKind = "example.ListEntities"
	pageToken, pageSize, err := pagination.DecryptString(ctx, paginationKind, req, defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}

	q := datastore.NewQuery("Entity")
	if pageToken != "" {
		cursor, err := datastore.DecodeCursor(ctx, pageToken)
		if err != nil {
			return nil, pagination.InvalidPageToken(err)
		}
		q = q.Start(cursor)
	}

	resp = &examplespb.ListResponse{}
	err = datastore.Run(ctx, q, func(e *Entity, cursorCB datastore.CursorCB) error {
		if !e.canRead(ctx) {
			return nil // continue fetching
		}
		resp.Records = append(resp.Records, e.Value)
		if len(resp.Records) < int(pageSize) {
			return nil // continue fetching
		}
		// Fetched all the entities we wanted.
		cursor, err := cursorCB()
		if err != nil {
			return err
		}
		if err := pagination.EncryptString(ctx, paginationKind, resp, cursor.String()); err != nil {
			return err
		}
		return datastore.Stop
	})
	if err != nil {
		return nil, errors.Annotate(err, "failed to run the DS query").Tag(transient.Tag).Err()
	}
	return resp, nil
}
