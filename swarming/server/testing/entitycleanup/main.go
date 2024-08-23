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
	"sync/atomic"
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
	"go.chromium.org/luci/server/dsmapper/dsmapperlite"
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

type shard struct {
	ctx   context.Context
	idx   int
	eg    *errgroup.Group
	batch []*datastore.Key
	total int
}

func (s *shard) visit(key *datastore.Key) {
	s.total++
	s.batch = append(s.batch, key)
	if len(s.batch) >= 100 {
		s.flush()
	}
}

func (s *shard) flush() {
	if len(s.batch) > 0 {
		b := s.batch
		s.batch = nil
		s.eg.Go(func() error {
			s.exec(b)
			return nil
		})
	}
}

func (s *shard) exec(b []*datastore.Key) {
	var err error
	for i := 0; i < 3; i++ {
		err = datastore.Delete(s.ctx, b)
		if err == nil {
			break
		} else {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if err != nil {
		logging.Errorf(s.ctx, "%s", err)
	}
}

func (s *shard) report() {
	logging.Infof(s.ctx, "Shard #%d processed %d entities", s.idx, s.total)
}

func reallyRun(ctx context.Context) error {
	eg, _ := errgroup.WithContext(ctx)
	eg.SetLimit(200)
	defer eg.Wait()
	shards := make([]*shard, 256)
	for i := range shards {
		shards[i] = &shard{ctx: ctx, idx: i, eg: eg}
	}
	var total atomic.Int64
	err := dsmapperlite.Map(ctx,
		datastore.NewQuery("BotRoot"), len(shards), 300,
		func(ctx context.Context, shard int, key *datastore.Key) error {
			shards[shard].visit(key)
			if processed := total.Add(1); processed%1000 == 0 {
				logging.Infof(ctx, "Visited %d entities", processed)
			}
			return nil
		},
	)
	if err != nil {
		logging.Errorf(ctx, "Mapping failed: %s", err)
	}
	for _, s := range shards {
		s.flush()
	}
	eg.Wait()
	for _, s := range shards {
		s.report()
	}
	return nil
}
