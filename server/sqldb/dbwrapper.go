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

package sqldb

import (
	"context"
	"database/sql"
)

// Rows is a subset of the API of sql.Rows.
type Rows interface {
	Next() bool
	Close() error
	Scan(dest ...any) error
	Err() error
}

var _ Rows = &sql.Rows{}

// DB is a subset of the API of sql.DB.
type DB interface {
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
	PingContext(ctx context.Context) error
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type dbWrapper struct {
	impl *sql.DB
}

// QueryContext issues a query with a deadline.
func (wrapper dbWrapper) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	rows, err := wrapper.impl.QueryContext(ctx, query, args...)
	return rows, err
}

// PingContext pings a database with a deadline.
func (wrapper dbWrapper) PingContext(ctx context.Context) error {
	return wrapper.impl.PingContext(ctx)
}

// ExecContext executes a statement with a deadline.
func (wrapper dbWrapper) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	res, err := wrapper.impl.ExecContext(ctx, query, args...)
	return res, err
}
