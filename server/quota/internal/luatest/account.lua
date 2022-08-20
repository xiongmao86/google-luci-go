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


function dumpTable(table, depth)
  if depth == nil then
    depth = 0
  end
  if (depth > 200) then
    print("Error: Depth > 200 in dumpTable()")
    return
  end
  for k,v in pairs(table) do
    if (type(v) == "table") then
      print(string.rep("  ", depth)..k..":")
      dumpTable(v, depth+1)
    else
      print(string.rep("  ", depth)..k..": ",v)
    end
  end
end

local KEYS = {"account_key"}
local accountPolicyNames = {"account_name"}

local cmsgpack = require 'lua-MessagePack/MessagePack'

local lu = require 'luaunit/luaunit'

local redisMock = loadfile('util/redis_mock.lua')
local UtilsFn = loadfile('../lua/utils.lua')
local AccountFn = loadfile('../lua/account.lua')

function init()
  local redis = redisMock()
  local utils = UtilsFn(redis, cmsgpack, KEYS, accountPolicyNames)
  return redis, utils, AccountFn(utils)
end

function testAccountGetEmpty()
  local _, _, Account = init()
  local account = Account:get({keyIdx=1, nameIdx=1})
  lu.assertNil(account.value, "getting non-existant account OK")
  lu.assertEquals(account._key, "account_key", "account_key is saved")
  lu.assertEquals(account._field, "account_name", "account_name is saved")
end

function testSaveEmptyAccount()
  local redis, _, Account = init()
  local account = Account:get({keyIdx=1, nameIdx=1})
  account:write()
  lu.assertEquals(#redis.DATA, 0, "save is a NOOP until we set a value.")
end

-- version 0
-- ..
-- value        100
-- last_updated 123456789
-- last_refill  0
-- policy_key   ""
-- policy_name  ""
local packedAccount = "\000\149\100\206\007\091\205\021\000\160\160"

function testAccountSetValue()
  local redis, _, Account = init()
  local account = Account:get({keyIdx=1, nameIdx=1})
  account:setValue(100)
  lu.assertEquals(account.value, 100, "we can set a value")
  lu.assertTrue(account._need_write, "and marks the account dirty")

  account:write()
  lu.assertEquals(redis.DATA["account_key"]["account_name"], packedAccount, "data is saved in packed form")
end

function testAccountLoad()
  local redis, util, Account = init()
  redis.call("HSET", "account_key", "account_name", packedAccount)
  local account = Account:get({keyIdx=1, nameIdx=1})

  lu.assertEquals(account.value, 100)
  lu.assertEquals(account.last_updated, 123456789)
end

return lu.LuaUnit.run("-v")
