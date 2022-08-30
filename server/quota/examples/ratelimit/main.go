// Copyright 2022 The LUCI Authors.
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

// Package main contains a binary demonstrating how to use the server/quota
// module to implement rate limiting for requests.
package main

import (
	"net/http"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/quota"
	"go.chromium.org/luci/server/quota/quotapb"
	"go.chromium.org/luci/server/redisconn"
	"go.chromium.org/luci/server/router"

	// patches quota lua script to be compatible with miniredis.
	// DO NOT USE IN PRODUCTION. Just omit this. Seriously.
	_ "go.chromium.org/luci/server/quota/quotatestmonkeypatch"
)

var quotaApp = quota.ApplicationOptions{
	ResourceTypes: map[string]bool{
		"qps": true,
	},
}.Register("example")

func main() {
	modules := []module.Module{
		quota.NewModuleFromFlags(),
		redisconn.NewModuleFromFlags(),
	}

	// Configure an in-memory redis database.
	s, err := miniredis.Run()
	if err != nil {
		panic(err)
	}
	defer s.Close()

	server.Main(nil, modules, func(srv *server.Server) error {
		// Register &redis.Pool.
		srv.Context = redisconn.UsePool(srv.Context, &redis.Pool{
			Dial: func() (redis.Conn, error) {
				return redis.Dial("tcp", s.Addr())
			},
		})
		conn, err := redisconn.Get(srv.Context)
		if err != nil {
			logging.Errorf(srv.Context, "unable to connect to redis; are you running it at localhost:6379?")
			return err
		}
		defer conn.Close()

		myRealm := "@internal:" + srv.Options.CloudProject
		vers, err := quotaApp.LoadPoliciesAuto(srv.Context, myRealm, &quotapb.PolicyConfig{
			Policies: map[string]*quotapb.Policy{
				"global-rate-limit": {Default: 10, Limit: 60, Refill: &quotapb.Policy_Refill{Units: 10, EverySecs: 10}},
			},
		})
		if err != nil {
			panic(err)
		}

		account := quotaApp.Account(myRealm, "qps", "", "global")
		policy := quotaApp.Policy(myRealm, vers, "global-rate-limit")

		// Set up a rate-limited endpoint by debiting 60 resources every time.
		// Returns an error if enough resources aren't available.
		srv.Routes.GET("/global-rate-limit-endpoint", nil, func(c *router.Context) {
			err := quota.Adjust(c.Context, "", quota.UpdateOp(account, policy, -1))
			switch err {
			case nil:
				_, _ = c.Writer.Write([]byte("OK\n"))
			case quota.ErrInsufficientQuota:
				http.Error(c.Writer, "rate limit exceeded", http.StatusTooManyRequests)
			default:
				errors.Log(c.Context, errors.Annotate(err, "debit quota").Err())
				http.Error(c.Writer, err.Error(), http.StatusInternalServerError)
			}
		})

		// Set up a quota reset endpoint by restoring 60 resources every time.
		// The total resources cap at 60, so repeated calls are fine.
		srv.Routes.GET("/global-rate-limit-reset", nil, func(c *router.Context) {
			err := quota.Adjust(c.Context, "", quota.SetDefaultOp(account, policy))
			switch err {
			case nil:
				_, _ = c.Writer.Write([]byte("OK\n"))
			default:
				errors.Log(c.Context, errors.Annotate(err, "credit quota").Err())
				http.Error(c.Writer, err.Error(), http.StatusInternalServerError)
			}
		})
		return nil
	})
}
