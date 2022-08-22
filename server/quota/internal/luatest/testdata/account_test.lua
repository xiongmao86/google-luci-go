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
  local _, utils, Account = init_test()
  local account = Account:get(utils.ParseObjRef(AccountIdxRef))
  lu.assertNil(account.value, "getting non-existant account OK")
  lu.assertEquals(account._ref.key, "account_key", "account_key is saved")
  lu.assertEquals(account._ref.field, "account_name", "account_name is saved")
end

function testSaveEmptyAccount()
  local redis, utils, Account = init_test()
  local account = Account:get(utils.ParseObjRef(AccountIdxRef))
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
  local redis, utils, Account = init_test()
  local account = Account:get(utils.ParseObjRef(AccountIdxRef))
  account:setValue(100)
  lu.assertEquals(account.value, 100, "we can set a value")
  lu.assertTrue(account._need_write, "and marks the account dirty")

  account:write()
  lu.assertEquals(redis.DATA["account_key"]["account_name"], packedAccount, "data is saved in packed form")
end

function testAccountLoad()
  local redis, utils, Account = init_test()
  redis.call("HSET", "account_key", "account_name", packedAccount)
  local account = Account:get(utils.ParseObjRef(AccountIdxRef))

  lu.assertEquals(account.value, 100)
  lu.assertEquals(account.last_updated, 123456789)
end

-- TODO: test policy assignment and refill

return lu.LuaUnit.run("-v")
