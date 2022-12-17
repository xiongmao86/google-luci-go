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

function testAccountGetEmpty()
  local account = Account:get(KEYS[1])
  lu.assertTrue(account.new, "getting non-existant account OK")
  lu.assertEquals(account.key, KEYS[1], "account key is saved")
end

function testSaveEmptyAccount()
  local account = Account:get(KEYS[1])
  account:write()
  lu.assertEquals(#redis.DATA, 0, "save is a NOOP until we set a value.")
end

-- Use `./dumper -type Account -out msgpackpb+lua`
--
-- {
--  "balance": 100,
--  "updated_ts": "2022-12-12T08:41:26+00:00"
-- }
--
-- The msgpackpb+pretty of this is:
-- [
--   8i100,
--   [
--     32u1670834486,
--   ],
-- ]
local packedAccount = "\146d\145\206c\150\2336"

function testAccountSetValue()
  local account = Account:get(KEYS[1])
  account.pb.balance = 100

  account:write()
  lu.assertEquals(redis.DATA[KEYS[1]], packedAccount, "data is saved in packed form")
end

function testAccountLoad()
  redis.call("SET", KEYS[1], packedAccount)
  local account = Account:get(KEYS[1])

  lu.assertEquals(account.pb.balance, 100)
  lu.assertEquals(account.pb.updated_ts.seconds, 1670834486)
end

function testNilAccountSetPolicy()
  local account = Account:get(KEYS[1])
  local policy = {
    policy_ref = PB.new("go.chromium.org.luci.server.quota.quotapb.PolicyRef", {
      config = "policy_key",
      key = "policy_name",
    }),
    pb = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
      default = 100,
      limit = 1000,
      refill = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy.Refill", {
        units = 1,
        interval = 1,
      }),
      lifetime = PB.new("google.protobuf.Duration", {
        seconds = 123,
      })
    }),
  }

  account:setPolicy(policy)

  lu.assertEquals(account.pb.balance, policy.pb.default)

  account:write()

  lu.assertEquals(account.pb.updated_ts, Utils.NOW)

  lu.assertEquals(redis.DATA[KEYS[1]], "\149d\145\206c\150\2336\145\206c\150\2336\146\170policy_key\171policy_name\132\001d\002\205\003\232\003\146\001\001\005\145{")
  lu.assertEquals(redis.TTL[KEYS[1]], 123000)
end

function testNilAccountSetPolicyNoRefill()
  local account = Account:get(KEYS[1])
  local policy = {
    policy_ref = PB.new("go.chromium.org.luci.server.quota.quotapb.PolicyRef", {
      config = "policy_key",
      key = "policy_name",
    }),
    pb = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
      default = 100,
      limit = 1000,
      lifetime = PB.new("google.protobuf.Duration", {
        seconds = 123,
      })
    }),
  }

  account:setPolicy(policy)

  lu.assertEquals(account.pb.balance, policy.pb.default)
  lu.assertEquals(account.pb.updated_ts, Utils.NOW)

  account:write()

  lu.assertEquals(redis.DATA[KEYS[1]], "\149d\145\206c\150\2336\145\206c\150\2336\146\170policy_key\171policy_name\131\001d\002\205\003\232\005\145{")
  lu.assertEquals(redis.TTL[KEYS[1]], 123000)
end

function testNilAccountSetPolicyInfinite()
  local account = Account:get(KEYS[1])
  local policy = {
    policy_ref = PB.new("go.chromium.org.luci.server.quota.quotapb.PolicyRef", {
      config = "policy_key",
      key = "policy_name",
    }),
    pb = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
      default = 100,
      limit = 1000,
      refill = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy.Refill", {
        units = 1,
        interval = 0, -- infinity
      }),
      lifetime = PB.new("google.protobuf.Duration", {
        seconds = 123,
      })
    }),
  }

  account:setPolicy(policy)
  lu.assertEquals(account.pb.balance, policy.pb.limit)

  -- note; this is not quite real, ApplyOps would be the only way to do this,
  -- and it will explicitly avoid decreasing the balance. However applyRefill
  -- on get should restore this.
  account.pb.balance = 2
  lu.assertEquals(account.pb.balance, 2)

  account:write()
  Account.CACHE = {}
  account = Account:get(KEYS[1])
  lu.assertEquals(account.pb.balance, policy.pb.limit)

  lu.assertEquals(redis.DATA[KEYS[1]], "\149\002\145\206c\150\2336\145\206c\150\2336\146\170policy_key\171policy_name\132\001d\002\205\003\232\003\145\001\005\145{")
  lu.assertEquals(redis.TTL[KEYS[1]], 123000)
end

function testAccountSetPolicyRefill()
  local account = Account:get(KEYS[1])
  account.pb.balance = 100
  account:write()

  lu.assertEquals(account.pb.balance, 100)
  lu.assertEquals(account.pb.updated_ts, Utils.NOW)

  Utils.NOW.seconds = Utils.NOW.seconds + 3

  local policy = {
    policy_ref = PB.new("go.chromium.org.luci.server.quota.quotapb.PolicyRef", {
      config = "policy_key",
      key = "policy_name",
    }),
    pb = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy", {
      default = 100,
      limit = 1000,
      refill = PB.new("go.chromium.org.luci.server.quota.quotapb.Policy.Refill", {
        units = 1,
        interval = 2,
      }),
      lifetime = PB.new("google.protobuf.Duration", {
        seconds = 123,
      })
    }),
  }

  account:setPolicy(policy)

  lu.assertEquals(account.pb.balance, 100)
  lu.assertEquals(account.pb.policy_ref.config, "policy_key")
  lu.assertEquals(account.pb.policy_ref.key, "policy_name")
  lu.assertEquals(account.pb.policy.limit, 1000)
  lu.assertEquals(account.pb.policy.refill.interval, 2)
  lu.assertEquals(account.pb.policy_change_ts, Utils.NOW)

  account:write()

  Utils.NOW.seconds = Utils.NOW.seconds + 3
  Account.CACHE = {}
  account = Account:get(KEYS[1])
  lu.assertEquals(account.pb.balance, 102)

  Utils.NOW.seconds = Utils.NOW.seconds + 1
  Account.CACHE = {}
  account = Account:get(KEYS[1])
  lu.assertEquals(account.pb.balance, 102)

  Utils.NOW.seconds = Utils.NOW.seconds + 1
  Account.CACHE = {}
  account = Account:get(KEYS[1])
  lu.assertEquals(account.pb.balance, 103)

  account:write()
  lu.assertEquals(redis.DATA[KEYS[1]], "\149g\145\206c\150\233>\145\206c\150\2339\146\170policy_key\171policy_name\132\001d\002\205\003\232\003\146\001\002\005\145{")
  lu.assertEquals(redis.TTL[KEYS[1]], 123000)
end

function testAccountBalanceExtreme()
  local account = Account:get(KEYS[1])
  account.pb.balance = 9007199254740991
  account:write() -- ok

  account.pb.balance = 9007199254740991 + 1
  lu.assertErrorMsgContains("overflow", account.write, account)

  account.pb.balance = -9007199254740991
  account:write() -- ok

  account.pb.balance = -9007199254740991 - 1
  print(account.pb.balance)
  lu.assertErrorMsgContains("underflows", account.write, account)
end

return lu.LuaUnit.run("-v")
