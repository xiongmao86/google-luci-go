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


KEYS = {"account_key", "policy_key"}
accountPolicyNames = {"account_name", "policy_name"}
lu = require 'luaunit/luaunit'

AccountIdxRef = {1, 1}
PolicyIdxRef = {2, 2}

local cmsgpack = require 'lua-MessagePack/MessagePack'
local UtilsFn = loadfile('../../lua/utils.lua')
local AccountFn = loadfile('../../lua/account.lua')
local PolicyFn = loadfile('../../lua/policy.lua')
local ApplyOpsFn = loadfile('../../lua/ops.lua')

redis = {
  DATA = {}
}

function redis.call(method, ...)
  if method == "HGET" then
    if arg.n ~= 2 then
      error(string.format("TEST ERROR: redis:call: HGET: wrong arg.n: %d != 2", arg.n))
    end
    local key, field = unpack(arg)
    return (redis.DATA[key] or {})[field]
  elseif method == "HSET" then
    if arg.n ~= 3 then
      error(string.format("TEST ERROR: redis:call: HSET: wrong arg.n: %d != 3", arg.n))
    end
    local key, field, value = unpack(arg)
    if type(value) ~= "string" then
      error(string.format("TEST ERROR: redis:call: HSET: bad value type: %s", type(vale)))
    end
    local hash = redis.DATA[key]
    if hash == nil then
      hash = {}
      redis.DATA[key] = hash
    end
    hash[field] = value
    return
  elseif method == "TIME" then
    return {123456789, nil}
  end
  error(string.format("TEST ERROR: redis.call unsupported method %s", method))
end

function init_test()
  -- reset mutable globals
  KEYS = {"account_key", "policy_key"}
  accountPolicyNames = {"account_name", "policy_name"}
  redis.DATA = {}

  local utils = UtilsFn(redis, cmsgpack, KEYS, accountPolicyNames)
  return redis, utils, AccountFn(utils), PolicyFn(utils), ApplyOpsFn()
end
