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
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/common/system/signals"
	"go.chromium.org/luci/gae/impl/cloud"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/hardcoded/chromeinfra"
)

var (
	cloudProject = flag.String("cloud-project", "", "Cloud Datastore cloud project")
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
		option.WithGRPCConnectionPool(32),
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

type state struct {
	deleted int
	m       sync.Mutex
	emit    time.Time
}

func scanRange(ctx context.Context, from, to time.Time, s *state) error {
	eg, _ := errgroup.WithContext(ctx)
	eg.SetLimit(5)
	defer eg.Wait()

	q := datastore.NewQuery("BotEvent").
		Gt("ts", from.UTC()).
		Lte("ts", to.UTC()).
		KeysOnly(true)

	var batch []*datastore.Key
	var total int
	report := time.Now().Add(5 * time.Second)

	logging.Infof(ctx, "Scanning %s-%s", from, to)
	err := datastore.Run(ctx, q, func(key *datastore.Key) error {
		total++
		batch = append(batch, key)
		if len(batch) > 100 {
			b := batch
			batch = nil
			eg.Go(func() error {
				var err error
				for i := 0; i < 3; i++ {
					err = datastore.Delete(ctx, b)
					if err == nil {
						break
					} else {
						time.Sleep(200 * time.Millisecond)
					}
				}
				if err != nil {
					logging.Errorf(ctx, "%s", err)
				} else {
					s.m.Lock()
					s.deleted += len(b)
					if time.Now().After(s.emit) {
						s.emit = time.Now().Add(time.Second)
						logging.Infof(ctx, "Deleted %d", s.deleted)
					}
					s.m.Unlock()
				}
				return nil
			})
		}
		if time.Now().After(report) {
			report = time.Now().Add(5 * time.Second)
			logging.Infof(ctx, "Still scanning %s-%s: %d entities", from, to, total)
		}
		return nil
	})
	if err != nil {
		logging.Errorf(ctx, "Scan aborted %s-%s: %s (%d entities)", from, to, err, total)
		return err
	}
	logging.Warningf(ctx, "Scan finished %s-%s: %d entities", from, to, total)
	return nil
}

func reallyRun(ctx context.Context) error {
	oldest, err := time.Parse(time.RFC822, "24 Mar 24 10:00 PST")
	if err != nil {
		return err
	}
	cutoff, err := time.Parse(time.RFC822, "10 Jul 24 10:00 PST")
	if err != nil {
		return err
	}

	const timeStep = 24 * time.Hour

	eg, _ := errgroup.WithContext(ctx)
	st := &state{emit: time.Now()}

	cursor := oldest
	for cursor.Before(cutoff) {
		from := cursor
		to := cursor.Add(timeStep)
		if to.After(cutoff) {
			to = cutoff
		}
		cursor = to

		eg.Go(func() error {
			scanRange(ctx, from, to, st)
			return nil
		})
	}

	eg.Wait()
	return nil
}
