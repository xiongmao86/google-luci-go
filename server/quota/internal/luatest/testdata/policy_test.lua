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

function testPolicyGetEmpty()
  lu.assertErrorMsgContains("MISSING POLICY", function()
    Policy:get(Utils.ParseObjRef(PolicyIdxRef))
  end)
end

function writePolicy(ref, policy)
  local refill = {0, 0}
  if policy.refill then
    refill = {policy.refill.units, policy.refill.every_secs}
  end
  local data = cmsgpack.pack(Policy.CUR_VERSION) .. cmsgpack.pack({
    policy.default or 0,
    policy.limit or 0,
    refill,
    policy.lifetime_secs or 0,
  })
  redis.call("HSET", ref.key, ref.field, data)
end

function testPolicyGet()
  local ref = Utils.ParseObjRef(PolicyIdxRef)
  writePolicy(ref, {
    default = 20,
    limit = 100,
    refill = { units = 1, every_secs = 100 },
    lifetime_secs = 3600,
  })

  local expectedPolicy = "\000\148\020d\146\001d\205\014\016"
  lu.assertEquals(redis.DATA["policy_key"]["policy_name"], expectedPolicy)

  local policy = Policy:get(ref)
  lu.assertEquals(policy.default, 20)
  lu.assertEquals(policy.limit, 100)
  lu.assertEquals(policy.refill, {units = 1, every_secs = 100})
  lu.assertEquals(policy.lifetime_secs, 3600)
  lu.assertEquals(policy.refill_special, nil)
end

function testPolicyGetNoRefill()
  local ref = Utils.ParseObjRef(PolicyIdxRef)
  writePolicy(ref, {
    default = 20,
    limit = 100,
    lifetime_secs = 3600,
  })

  local expectedPolicy = "\000\148\020d\146\000\000\205\014\016"
  lu.assertEquals(redis.DATA["policy_key"]["policy_name"], expectedPolicy)

  local policy = Policy:get(ref)
  lu.assertEquals(policy.default, 20)
  lu.assertEquals(policy.limit, 100)
  lu.assertEquals(policy.refill, nil)
  lu.assertEquals(policy.lifetime_secs, 3600)
  lu.assertEquals(policy.refill_special, nil)
end

function testPolicyGetInfiniteRefill()
  local ref = Utils.ParseObjRef(PolicyIdxRef)
  writePolicy(ref, {
    default = 20,
    limit = 100,
    refill = {units = 1, every_secs = 0},
  })

  local expectedPolicy = "\000\148\020d\146\001\000\000"
  lu.assertEquals(redis.DATA["policy_key"]["policy_name"], expectedPolicy)

  local policy = Policy:get(ref)
  lu.assertEquals(policy.refill_special, 100)
end

function testPolicyGetBlackHole()
  local ref = Utils.ParseObjRef(PolicyIdxRef)
  writePolicy(ref, {
    default = 20,
    limit = 100,
    refill = {units = -1, every_secs = 0},
  })

  local expectedPolicy = "\000\148\020d\146\255\000\000"
  lu.assertEquals(redis.DATA["policy_key"]["policy_name"], expectedPolicy)

  local policy = Policy:get(ref)
  lu.assertEquals(policy.refill_special, 0)
end

function testPolicyCheckFinite()
  local p = {limit=1000}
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
  local p = {limit=1000, refill_special=1000}
  -- current @ 0 will be considered to be `limit` if current is in-bounds
  lu.assertEquals(Policy.check(p, 0, 0), nil)
  lu.assertEquals(Policy.check(p, 0, 1000), nil)
  lu.assertEquals(Policy.check(p, 0, 500), nil)

  -- if current is out-of-bounds, it's not affected by a special refill policy,
  -- i.e. too-high balances can be made less-too-high and too-low balances can
  -- be made less-too-low.
  lu.assertEquals(Policy.check(p, 2000, 1000), nil)
  lu.assertEquals(Policy.check(p, -2000, -1000), nil)

  -- finally, an infinite refill still doesn't let you over or under-draw.
  lu.assertEquals("overflow", Policy.check(p, 0, 1001))
  lu.assertEquals("underflow", Policy.check(p, 0, -1))
end

function testPolicyCheckZero()
  local p = {limit=1000, refill_special=0}
  -- current @ 0 will be considered to be 0 if current is in-bounds
  lu.assertEquals(Policy.check(p, 0, 0), nil)

  lu.assertEquals(Policy.check(p, 0, 1000), "overflow")
  lu.assertEquals(Policy.check(p, 100, 1), "overflow")
  lu.assertEquals(Policy.check(p, -100, 1), "overflow")
  lu.assertEquals(Policy.check(p, 0, 1), "overflow")

  lu.assertEquals(Policy.check(p, 0, -1), "underflow")

  -- if current is out-of-bounds, it's not affected by a special refill policy,
  -- i.e. too-high balances can be made less-too-high and too-low balances can
  -- be made less-too-low.
  lu.assertEquals(Policy.check(p, 2000, 1000), nil)
  lu.assertEquals(Policy.check(p, -2000, -1000), nil)
end

return lu.LuaUnit.run("-v")
