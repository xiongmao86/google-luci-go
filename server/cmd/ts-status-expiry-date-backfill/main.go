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
)

// StatusExpiration is used to derive ExpiryDate field of the datastore
// entity and is equivilant to 140 days.
//
// It defines how long to keep status entries in the datastore before they
// are cleaned up by a TTL policy.
const StatusExpiration time.Duration = 3360 * time.Hour

var (
	cloudProject = flag.String("cloud-project", "", "Cloud Datastore cloud project")
	rewrite      = flag.Bool("rewrite", false, "If set, overwrite ExpiryAt if it is missing or invalid")
	workers      = flag.Int("workers", 256, "Number of goroutines doing rewrites")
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

	if err := run(ctx); err != nil {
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
		option.WithGRPCConnectionPool(*workers/16),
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

type Status struct {
	_kind  string                `gae:"$kind,Status"`
	_extra datastore.PropertyMap `gae:"-,extra"`

	ID int64 `gae:"$id"`

	Message    string    `gae:"message"`
	Username   string    `gae:"username"`
	Date       time.Time `gae:"date"`
	ExpiryDate time.Time `gae:"expiry_date"`
}

func reallyRun(ctx context.Context) error {
	statuses := make(chan *Status, 50000)
	visitor := visitor{
		now:        clock.Now(ctx).UTC(),
		rewrite:    *rewrite,
		nextReport: clock.Now(ctx).Add(time.Second),
	}

	// A goroutine pool to process visited entities.
	gr, gctx := errgroup.WithContext(ctx)
	for i := 0; i < *workers; i++ {
		gr.Go(func() error {
			for s := range statuses {
				visitor.process(gctx, s)
				visitor.reportMaybe(gctx)
			}
			return nil
		})
	}

	// A mapper that feeds entities to the visitor goroutine pool.
	logging.Infof(ctx, "Visiting Session entities...")
	mapErr := dsmapperlite.Map(ctx, datastore.NewQuery("Status"), 32, 1000,
		func(ctx context.Context, _ int, s *Status) error {
			if visitor.visit(ctx, s) {
				statuses <- s
			}
			visitor.reportMaybe(ctx)
			return nil
		},
	)
	close(statuses)
	visitor.visitedAll(ctx)
	grErr := gr.Wait()

	visitor.report(ctx, true)

	if grErr != nil {
		return errors.Annotate(grErr, "when processing Status entity").Err()
	}
	if mapErr != nil {
		return errors.Annotate(mapErr, "when visiting Status entity").Err()
	}
	return nil
}

type visitor struct {
	now     time.Time
	rewrite bool

	m sync.Mutex

	visited       int // total number of entities visited
	noExpiry      int // entities without ExpireAt field
	expiryValid   int // entities with correct ExpireAt
	expiryInvalid int // entities with present, but invalid ExpireAt
	expiryUnknown int // entities with unpopulated LastRefresh

	expiredForReal     int // expired entities with ExpireAt set
	freshForReal       int // fresh entities with ExpireAt set
	expiredWhenUpdated int // expired entities without ExpireAt set yet
	freshWhenUpdated   int // fresh entities without ExpireAt set yet

	pendingRewrite int // entities queued for rewrite

	rewritten int // total number of successfully updated entities
	errors    int // total number of update errors

	reportM      sync.Mutex
	nextReport   time.Time // when to print the next progress report
	doneVisiting bool      // true if done visiting, but still processing
}

// visit returns true if a session needs to be processed.
func (v *visitor) visit(ctx context.Context, s *Status) bool {
	v.m.Lock()
	defer v.m.Unlock()

	v.visited++

	var expectedExpiry time.Time
	expectedExpiry = expectedExpiryAt(s)

	if s.ExpiryDate.IsZero() {
		v.noExpiry++
	}

	if expectedExpiry.IsZero() {
		v.expiryUnknown++
	}

	if !s.ExpiryDate.IsZero() && !expectedExpiry.IsZero() {
		if s.ExpiryDate.Equal(expectedExpiry) {
			v.expiryValid++
			if v.now.After(s.ExpiryDate) {
				v.expiredForReal++
			} else {
				v.freshForReal++
			}
		} else {
			v.expiryInvalid++
		}
	}

	needRewrite := !expectedExpiry.IsZero() && !s.ExpiryDate.Equal(expectedExpiry)
	if needRewrite {
		v.pendingRewrite++
		if v.now.After(expectedExpiry) {
			v.expiredWhenUpdated++
		} else {
			v.freshWhenUpdated++
		}
	}

	return needRewrite
}

// process updates a session.
func (v *visitor) process(ctx context.Context, s *Status) {
	var err error
	if v.rewrite {
		if err = updateExpiryDate(ctx, s.ID); err != nil {
			logging.Errorf(ctx, "%d: %s", s.ID, err)
		}
	}

	v.m.Lock()
	defer v.m.Unlock()

	v.pendingRewrite--
	if v.rewrite {
		if err != nil {
			v.errors++
		} else {
			v.rewritten++
		}
	}
}

// visitedAll is called when all sessions are visited.
func (v *visitor) visitedAll(ctx context.Context) {
	v.reportM.Lock()
	v.doneVisiting = true
	v.reportM.Unlock()
	v.report(ctx, true)
}

// reportMaybe prints a progress report if it is time.
func (v *visitor) reportMaybe(ctx context.Context) {
	now := clock.Now(ctx)

	v.reportM.Lock()
	needReport := now.After(v.nextReport)
	if needReport {
		v.nextReport = now.Add(time.Second)
	}
	doneVisiting := v.doneVisiting
	v.reportM.Unlock()

	if needReport {
		v.report(ctx, doneVisiting)
	}
}

// report prints a progress report.
func (v *visitor) report(ctx context.Context, doneVisiting bool) {
	v.m.Lock()
	defer v.m.Unlock()

	logging.Infof(ctx, "-------------------------------------------")
	if doneVisiting {
		logging.Infof(ctx, "All visited entities:                     %d", v.visited)
	} else {
		logging.Infof(ctx, "Entities visited so far:                  %d", v.visited)
	}
	logging.Infof(ctx, "Entities without ExpiryDate:                %d", v.noExpiry)
	logging.Infof(ctx, "Entities with valid ExpiryDate:             %d", v.expiryValid)
	logging.Infof(ctx, "Entities with invalid ExpiryDate:           %d", v.expiryInvalid)
	logging.Infof(ctx, "Entities already pending TTL cleanup:     %d", v.expiredForReal)
	logging.Infof(ctx, "Entities that aren't pending TTL cleanup: %d", v.freshForReal)
	logging.Infof(ctx, "Entities to become eligible for cleanup:  %d", v.expiredWhenUpdated)
	logging.Infof(ctx, "Entities to become fresh after rewrite:   %d", v.freshWhenUpdated)
	logging.Infof(ctx, "Entities pending rewrite by the tool:     %d", v.pendingRewrite)
	logging.Infof(ctx, "Successfully updated entities:            %d", v.rewritten)
	logging.Infof(ctx, "Update errors:                            %d", v.errors)
	logging.Infof(ctx, "-------------------------------------------")
}

func expectedExpiryAt(s *Status) time.Time {
	return s.Date.
		Add(StatusExpiration).
		Round(time.Microsecond). // datastore rounds timestamps to microseconds
		UTC()
}

func updateExpiryDate(ctx context.Context, sid int64) error {
	return datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		s := &Status{ID: sid}
		if err := datastore.Get(ctx, s); err != nil {
			return err
		}
		expected := expectedExpiryAt(s)
		if s.ExpiryDate.Equal(expected) {
			return nil
		}
		s.ExpiryDate = expected
		return datastore.Put(ctx, s)
	}, nil)
}
