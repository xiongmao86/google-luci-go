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

// Executable encryptedcookies-session-backfill backfills ExpireAt field in
// session datastore entities used by encryptedcookies module.
//
// First run in a dry run mode to see how many entities will be updated:
//
//	go run main.go -cloud-project <project-id>
//
// Then run for real:
//
//	go run main.go -cloud-project <project-id> -rewrite
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	cloudds "cloud.google.com/go/datastore"
	"golang.org/x/sync/errgroup"
	"google.golang.org/api/option"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/common/system/signals"
	"go.chromium.org/luci/gae/impl/cloud"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/hardcoded/chromeinfra"
	"go.chromium.org/luci/server/dsmapper/dsmapperlite"
	dssession "go.chromium.org/luci/server/encryptedcookies/session/datastore"
)

var (
	cloudProject = flag.String("cloud-project", "", "Cloud Datastore cloud project")
	rewrite      = flag.Bool("rewrite", false, "If set, overwrite ExpiryAt if it is missing or invalid")
)

func main() {
	flag.Parse()
	if *cloudProject == "" {
		fmt.Fprintf(os.Stderr, "-cloud-project is required\n")
		os.Exit(2)
	}

	ctx := gologger.StdConfig.Use(context.Background())
	ctx, cancel := context.WithCancel(ctx)
	signals.HandleInterrupt(cancel)

	if err := run(ctx); err != nil && ctx.Err() == nil {
		errors.Log(ctx, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	scopes := []string{
		"https://www.googleapis.com/auth/cloud-platform",
		"https://www.googleapis.com/auth/userinfo.email",
	}

	ts, err := auth.NewAuthenticator(ctx, auth.SilentLogin, chromeinfra.SetDefaultAuthOptions(auth.Options{
		Scopes: scopes,
	})).TokenSource()
	switch {
	case err == auth.ErrLoginRequired:
		return errors.Reason("Need to login. Run `luci-auth login -scopes \"%s\"`", strings.Join(scopes, " ")).Err()
	case err != nil:
		return errors.Annotate(err, "failed to get token source").Err()
	}

	client, err := cloudds.NewClient(ctx, *cloudProject,
		option.WithTokenSource(ts),
		option.WithGRPCConnectionPool(8),
	)
	if err != nil {
		return errors.Annotate(err, "failed to instantiate the datastore client").Err()
	}

	ctx = (&cloud.ConfigLite{
		ProjectID: *cloudProject,
		DS:        client,
	}).Use(ctx)

	return reallyRun(ctx)
}

func reallyRun(ctx context.Context) error {
	sessions := make(chan *dssession.SessionEntity, 1000)
	visitor := visitor{
		now:     clock.Now(ctx).UTC(),
		rewrite: *rewrite,
	}

	// A goroutine pool to process visited entities.
	gr, gctx := errgroup.WithContext(ctx)
	for i := 0; i < 32; i++ {
		gr.Go(func() error {
			for s := range sessions {
				visitor.visitOne(gctx, s)
			}
			return nil
		})
	}

	// A mapper that feeds entities to the visitor goroutine pool.
	logging.Infof(ctx, "Visiting Session entities...")
	mapErr := dsmapperlite.Map(ctx, datastore.NewQuery("encryptedcookies.Session"), 32, 1000,
		func(ctx context.Context, _ int, s *dssession.SessionEntity) error {
			sessions <- s
			return nil
		},
	)
	close(sessions)
	logging.Infof(ctx, "All entities visited, waiting for them to be processed")
	grErr := gr.Wait()

	logging.Infof(ctx, "All visited entities:                    %d", visitor.visited)
	logging.Infof(ctx, "Entities without ExpiryAt:               %d", visitor.noExpiry)
	logging.Infof(ctx, "Entities with valid ExpiryAt:            %d", visitor.expiryValid)
	logging.Infof(ctx, "Entities with invalid ExpiryAt:          %d", visitor.expiryInvalid)
	logging.Infof(ctx, "Entities already pending TTL cleanup:    %d", visitor.expiredForReal)
	logging.Infof(ctx, "Entities to become eligible for cleanup: %d", visitor.expiredWhenUpdated)
	logging.Infof(ctx, "Successfully updated entities:           %d", visitor.rewritten)
	logging.Infof(ctx, "Update errors:                           %d", visitor.errors)

	if grErr != nil {
		return errors.Annotate(grErr, "when processing SessionEntity").Err()
	}
	if mapErr != nil {
		return errors.Annotate(mapErr, "when visiting SessionEntity").Err()
	}
	return nil
}

type visitor struct {
	m       sync.Mutex
	now     time.Time
	rewrite bool

	visited       int // total number of entities visited
	noExpiry      int // entities without ExpireAt field
	expiryValid   int // entities with correct ExpireAt
	expiryInvalid int // entities with present, but invalid ExpireAt
	expiryUnknown int // entities with unpopulated LastRefresh

	expiredForReal     int // expired entities with ExpireAt set
	expiredWhenUpdated int // expired entities without ExpireAt set yet

	rewritten int // total number of successfully updated entities
	errors    int // total number of update errors
}

func (v *visitor) visitOne(ctx context.Context, s *dssession.SessionEntity) {
	var expectedExpiry time.Time
	if s.Session.GetLastRefresh() != nil {
		expectedExpiry = expectedExpiryAt(s)
	}

	v.m.Lock()
	v.visited++
	if s.ExpireAt.IsZero() {
		v.noExpiry++
	}
	if expectedExpiry.IsZero() {
		v.expiryUnknown++
	}
	if !s.ExpireAt.IsZero() && !expectedExpiry.IsZero() {
		if s.ExpireAt.Equal(expectedExpiry) {
			v.expiryValid++
			if v.now.After(s.ExpireAt) {
				v.expiredForReal++
			}
		}
	}
	needRewrite := !expectedExpiry.IsZero() && !s.ExpireAt.Equal(expectedExpiry)
	if needRewrite && v.now.After(expectedExpiry) {
		v.expiredWhenUpdated++
	}
	v.m.Unlock()

	if v.rewrite && needRewrite {
		err := updateExpiryAt(ctx, s.ID)
		if err != nil {
			logging.Errorf(ctx, "%s: %s", s.ID, err)
		}
		v.m.Lock()
		if err != nil {
			v.errors++
		} else {
			v.rewritten++
		}
		v.m.Unlock()
	}
}

func expectedExpiryAt(s *dssession.SessionEntity) time.Time {
	if s.Session.LastRefresh == nil {
		panic("LastRefresh must be populated")
	}
	return s.Session.LastRefresh.AsTime().
		Add(dssession.InactiveSessionExpiration).
		Round(time.Millisecond). // datastore rounds timestamps to ms
		UTC()
}

func updateExpiryAt(ctx context.Context, sid string) error {
	return datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		s := &dssession.SessionEntity{ID: sid}
		if err := datastore.Get(ctx, s); err != nil {
			return err
		}
		if s.Session.LastRefresh == nil {
			return errors.New("field LastRefresh is suddenly nil")
		}
		expected := expectedExpiryAt(s)
		if s.ExpireAt.Equal(expected) {
			return nil
		}
		s.ExpireAt = expected
		return datastore.Put(ctx, s)
	}, nil)
}
