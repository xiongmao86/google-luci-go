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

package quota_test

import (
	"context"
	"fmt"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"

	"go.chromium.org/luci/server/quota"
	"go.chromium.org/luci/server/redisconn"

	"go.chromium.org/luci/server/quota/quotapb"
	_ "go.chromium.org/luci/server/quota/quotatestmonkeypatch"
)

func ExampleApplyOps() {
	// NOTE: Typically this would be done at the module level. It is important for
	// all `quotapb.Register` calls to be done before any calls to e.g.
	// `quota.ApplyOps`.
	var exampleTestApp = quota.Register("eta", &quota.ApplicationOptions{
		ResourceTypes: []string{
			"qps",
		},
	})

	// Some initial setup because we want the example to run in-process.
	//
	// This sort of preamble will be necessary in your application's integration
	// tests.
	//
	// Note the import:
	//
	//   import _ "go.chromium.org/luci/server/quota/quotatestmonkeypatch"
	//
	// This will inject a pure-lua implementation of msgpack into the backend
	// server scripts for the quota library, to work around miniredis' lack of a
	// msgpack implementation. However, all the code that runs after this is the
	// exact same lua script(s) which will run in production.
	//
	// miniredis is a pure-Go implementation of the Redis server, including a lua
	// interpreter.
	redisSrv, err := miniredis.Run()
	if err != nil {
		panic(err)
	}
	defer redisSrv.Close()

	// redisconn sets up a redis connection in the context, pointed at the
	// miniredis port. In production the
	// go.chromium.org/luci/server/redisconn.NewModuleFromFlags will parse
	// connection information from the CLI.
	//
	// See go.chromium.org/luci/server/quota/example/ratelimit for a working
	// server which uses the quota library and will operate against real
	// Redis.
	ctx := redisconn.UsePool(context.Background(), &redis.Pool{
		Dial: func() (redis.Conn, error) {
			return redis.Dial("tcp", redisSrv.Addr())
		},
	})

	// NOTE: You could control the clock here to test refill behavior if you
	// like:
	//   tc := testclock.New(testclock.TestRecentTimeUTC.Round(time.Microsecond))
	//   ctx = clock.Set(ctx, tc)
	//   redisSrv.SetTime(clock.Now(ctx))

	// Now all the "fake" stuff is out of the way, time for some actual usage.

	// First, load a policy in.
	//
	// Typically an application would manage policies in logical, atomic sets
	// (PolicyConfigs). As an example when an application may have multiple
	// PolicyConfig sets, consider the case when an application is serving
	// multiple customers, and each customer has a set of policies they want to
	// define for the application. The application could keep each customers'
	// policy configurations separate, one PolicyConfig per customer. It's
	// expected that each PolicyConfig would have hundreds or even thousands of
	// individual policies defined.
	//
	// In our example case, however, we want to have exactly one PolicyConfig with
	// exactly one policy.
	//
	// NOTE: This example has registered exampleTestApp with a single
	// ResourceType "qps". Only ResourceType values which were registered via
	// quota.Register are allowed.
	policyKey := &quotapb.PolicyKey{Namespace: "ns", Name: "cool people", ResourceType: "qps"}
	policyConfigID, err := exampleTestApp.LoadPoliciesAuto(ctx, "@internal:exampleTestApp", &quotapb.PolicyConfig{
		Policies: []*quotapb.PolicyConfig_Entry{
			{
				Key: policyKey,
				Policy: &quotapb.Policy{
					Default: 123,
					Limit:   5156,
					Refill: &quotapb.Policy_Refill{
						Units:    1,
						Interval: 4,
					},
				},
			},
		},
	})
	if err != nil {
		panic(err)
	}
	// policyConfigID would typically be saved into the database somewhere so that
	// when your server goes to make a quota operation it can quickly find the
	// current policy config to use.

	// Finally, we can use ApplyOps to set some account balances.

	// Your application should use a real requestID - a given requestID will cause
	// the quota library to return a cached response for 2 hours (currently
	// hard-coded, but easy to parameterize if needed) after use.
	rsp, err := quota.ApplyOps(ctx, "", []*quotapb.Op{
		{
			AccountId:  exampleTestApp.AccountID("project:realm", "cvgroup1", "username", "qps"),
			PolicyId:   &quotapb.PolicyID{Config: policyConfigID, Key: policyKey},
			RelativeTo: quotapb.Op_CURRENT_BALANCE, Delta: 5,
		},
	})
	if err != nil {
		panic(err)
	}

	// From `rsp` we can see that the account has the expected balance of 123+5.
	fmt.Printf("New account balance: %d\n", rsp.Results[0].NewBalance)

	// Output:
	// New account balance: 128
}
