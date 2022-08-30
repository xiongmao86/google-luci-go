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
  lu.assertNil(account.value, "getting non-existant account OK")
  lu.assertEquals(account._key, KEYS[1], "account key is saved")
end

function testSaveEmptyAccount()
  local account = Account:get(KEYS[1])
  account:write()
  lu.assertEquals(#redis.DATA, 0, "save is a NOOP until we set a value.")
end

-- version 0
-- ..
-- value        100
-- last_updated 123456789
-- last_refill  0
-- policy_ref   {"", ""}
local packedAccount = "\000\148d\206\a[\205\021\000\146\160\160"

function testAccountSetValue()
  local account = Account:get(KEYS[1])
  account:setValue(100)
  lu.assertEquals(account.value, 100, "we can set a value")
  lu.assertTrue(account._need_write, "and marks the account dirty")

  account:write()
  lu.assertEquals(redis.DATA[KEYS[1]], packedAccount, "data is saved in packed form")
end

function testAccountLoad()
  redis.call("SET", KEYS[1], packedAccount)
  local account = Account:get(KEYS[1])

  lu.assertEquals(account.value, 100)
  lu.assertEquals(account.last_updated, 123456789)
end

function testNilAccountSetPolicy()
  local account = Account:get(KEYS[1])
  local policy = {
    _ref={key="policy_key", field="policy_name"},
    default=100,
    limit=1000,
    refill={units=1, every_secs=1},
    lifetime_secs=100,
  }

  account:setPolicy(policy)

  lu.assertEquals(account.value, policy.default)
  lu.assertEquals(account.last_refill, Utils.NOW)

  lu.assertEquals(redis.DATA[KEYS[1]], "\000\148d\206\a[\205\021\206\a[\205\021\146\170policy_key\171policy_name")
  lu.assertEquals(redis.TTL[KEYS[1]], 100)
end

function testNilAccountSetPolicyNoRefill()
  local account = Account:get(KEYS[1])
  local policy = {
    _ref={key="policy_key", field="policy_name"},
    default=100,
    limit=1000,
    lifetime_secs=100,
  }

  account:setPolicy(policy)

  lu.assertEquals(account.value, policy.default)
  lu.assertEquals(account.last_refill, Utils.NOW)

  lu.assertEquals(redis.DATA[KEYS[1]], "\000\148d\206\a[\205\021\206\a[\205\021\146\170policy_key\171policy_name")
  lu.assertEquals(redis.TTL[KEYS[1]], 100)
end

function testNilAccountSetPolicyInfinite()
  local account = Account:get(KEYS[1])
  local policy = {
    _ref={key="policy_key", field="policy_name"},
    default=100,
    limit=1000,
    refill={units=1, every_secs=0},
    refill_special=1000, -- normally calculated implicitly by Policy:get
    lifetime_secs=100,
  }

  account:setPolicy(policy)

  lu.assertEquals(account.value, policy.limit)
  lu.assertEquals(account.last_refill, Utils.NOW)

  lu.assertEquals(redis.DATA[KEYS[1]], "\000\148\205\003\232\206\a[\205\021\206\a[\205\021\146\170policy_key\171policy_name")
  lu.assertEquals(redis.TTL[KEYS[1]], 100)
end

function testAccountSetPolicyRefill()
  local account = Account:get(KEYS[1])
  account:setValue(100)
  account:write()

  lu.assertEquals(account.value, 100)
  lu.assertEquals(account.last_refill, 0)

  Utils.NOW = Utils.NOW + 3

  local policy = {
    _ref={key="policy_key", field="policy_name"},
    default=100,
    limit=1000,
    refill={units=1, every_secs=2},
    lifetime_secs=100,
  }

  account:setPolicy(policy)

  lu.assertEquals(account.value, 101)
  lu.assertEquals(account.last_refill, T0+2)

  account:write()

  lu.assertEquals(redis.DATA[KEYS[1]], "\000\148\205\003\232\206\a[\205\021\206\a[\205\021\146\170policy_key\171policy_name")
  lu.assertEquals(redis.TTL[KEYS[1]], 100)
end

return lu.LuaUnit.run("-v")
