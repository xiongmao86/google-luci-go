-- Copyright 2022 The LUCI Authors
--
-- Licensed under the Apache License, Version 2.0 (the "License");
-- you may not use this file except in compliance with the License.
-- You may obtain a copy of the License at
--
--      http://www.apache.org/licenses/LICENSE-2.0
--
-- Unless required by applicable law or agreed to in writing, software
-- distributed under the License is distributed on an "AS IS" BASIS,
-- WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
-- See the License for the specific language governing permissions and
-- limitations under the License.

require 'test_fixtures'

function testPolicyGetMissing()
  local ref = PB.new("go.chromium.org.luci.server.quota.quotapb.PolicyRef", {
    config = "policy_config",
    key = "policy_name",
  })
  local status, out = pcall(function() Policy:get(ref) end)
  lu.assertFalse(status)
  lu.assertEquals(out, {code = 3}) -- 3 == FAIL_UNKNOWN_POLICY
end

function testPolicyGet()
  local ref = PB.new("go.chromium.org.luci.server.quota.quotapb.PolicyRef", {
    config = "policy_config",
    key = "policy_name",
  })
  local policy = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
    default = 20,
    limit = 100,
    refill = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy.Refill",  {
      units = 1,
      interval = 100,
    }),
    lifetime = PB.new("google.protobuf.Duration", {
      seconds = 3600,
    }),
  })
  redis.call("HSET", ref.config, ref.key, PB.marshal(policy))

  local expectedPolicy = "\132\001\020\002d\003\146\001d\005\145\205\014\016"
  lu.assertEquals(redis.DATA[ref.config][ref.key], expectedPolicy)

  local policy = Policy:get(ref)
  lu.assertEquals(policy.pb.default, 20)
  lu.assertEquals(policy.pb.limit, 100)
  lu.assertEquals(policy.pb.refill.units, 1)
  lu.assertEquals(policy.pb.refill.interval, 100)
  lu.assertEquals(policy.pb.lifetime.seconds, 3600)
end

function testPolicyCheckFinite()
  local p = {
    pb = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
      limit = 1000,
    }),
  }
  lu.assertEquals(Policy.check(p, 20, 300), nil)    -- increase < limit
  lu.assertEquals(Policy.check(p, 20, 5), nil)      -- decrease > 0
  lu.assertEquals(Policy.check(p, 20, 1000), nil)   -- increase == limit
  lu.assertEquals(Policy.check(p, 20, 0), nil)      -- decrease == 0

  lu.assertEquals(Policy.check(p, -100, 300), nil)  -- increase < limit
  lu.assertEquals(Policy.check(p, -100, -50), nil)  -- increase < limit
  lu.assertEquals(Policy.check(p, -100, 0), nil)    -- increase == 0
  lu.assertEquals(Policy.check(p, -100, 1000), nil) -- increase == limit

  lu.assertEquals(Policy.check(p, 2000, 300), nil)  -- decrease < limit
  lu.assertEquals(Policy.check(p, 2000, 1500), nil) -- decrease < limit
  lu.assertEquals(Policy.check(p, 2000, 1000), nil) -- decrease == limit
  lu.assertEquals(Policy.check(p, 2000, 0), nil)    -- decrease == 0

  lu.assertEquals("underflow", Policy.check(p, 20, -1))     -- decrease < 0
  lu.assertEquals("underflow", Policy.check(p, -100, -200)) -- decrease < 0

  lu.assertEquals("overflow", Policy.check(p, 20, 1001))   -- increase < limit
  lu.assertEquals("overflow", Policy.check(p, 1500, 2000)) -- increase < limit
end

function testPolicyCheckInf()
  local p = {
    pb = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
      limit = 1000,
      refill = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy.Refill", {
        units = 1,
      })
    }),
  }

  -- current @ anything w/ infinite refill is considered to be `limit`
  lu.assertEquals(Policy.check(p, 0, 0), nil)
  lu.assertEquals(Policy.check(p, 0, 1000), nil)
  lu.assertEquals(Policy.check(p, 0, 500), nil)
  lu.assertEquals(Policy.check(p, 2000, 1000), nil)
  lu.assertEquals(Policy.check(p, -2000, -1000), "underflow")
  lu.assertEquals(Policy.check(p, 0, 1001), "overflow")
  lu.assertEquals(Policy.check(p, 0, -1), "underflow")
end

function testPolicyCheckZero()
  local p = {
    pb = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
      limit = 0,
    }),
  }

  -- current @ 0 will be considered to be 0 if current is in-bounds
  lu.assertEquals(Policy.check(p, 0, 0), nil)

  lu.assertEquals(Policy.check(p, 0, 1000), "overflow")
  lu.assertEquals(Policy.check(p, 100, 1), nil)
  lu.assertEquals(Policy.check(p, -100, 1), "overflow")
  lu.assertEquals(Policy.check(p, 0, 1), "overflow")

  lu.assertEquals(Policy.check(p, 0, -1), "underflow")

  lu.assertEquals(Policy.check(p, 2000, 1000), nil)
  lu.assertEquals(Policy.check(p, -2000, -1000), nil)
end

return lu.LuaUnit.run("-v")
