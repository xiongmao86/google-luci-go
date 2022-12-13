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

lu = require 'luaunit/luaunit'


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


KEYS = {"account_key~account_name", "policy_key"}
policyNames = {"policy_name"}

PolicyIdxRef = {2, 1}

cmsgpack = require 'lua-MessagePack/MessagePack'

T0 = 123456789

redis = {
  DATA = {},
  TTL = {}
}

function redis.call(method, ...)
  local function check(nameTypes)
    if #nameTypes ~= arg.n then
      error(string.format("TEST ERROR: redis:call: %s: wrong arg.n: %d != %d", method, #nameTypes, args.n))
    end
    for i,nameType in ipairs(nameTypes) do
      local t = type(arg[i])
      local name, want = unpack(nameType)
      if t ~= want then
        error(string.format("TEST ERROR: redis:call: %s: bad %s type: %s, wanted :", method, name, t, want))
      end
    end
    return unpack(arg)
  end

  if method == "HGET" then
    local key, field = check({{"key", "string"}, {"field", "string"}})
    return (redis.DATA[key] or {})[field]
  end

  if method == "HSET" then
    local key, field, value = check({{"key", "string"}, {"field", "string"}, {"value", "string"}})
    local subCache = redis.DATA[key]
    if subCache == nil then
      subCache = {}
      redis.DATA[key] = subCache
    end
    subCache[field] = value
    return
  end

  if method == "GET" then
    local key = check({{"key", "string"}})
    return redis.DATA[key]
  end

  if method == "SET" then
    local key, value = check({{"key", "string"}, {"value", "string"}})
    redis.DATA[key] = value
    redis.TTL[key] = nil
    return
  end

  if method == "SETEX" then
    local key, value, exp = check({{"key", "string"}, {"value", "string"}, {"exp", "number"}})
    redis.DATA[key] = value
    redis.TTL[key] = exp
    return
  end

  if method == "TIME" then
    check({})
    return {T0, nil}
  end

  error(string.format("TEST ERROR: redis.call unsupported method %s", method))
end

Utils = loadfile('../../lua/utils.lua')(policyNames)
Policy = loadfile('../../lua/policy.lua')(Utils)
Account = loadfile('../../lua/account.lua')(Utils)
ApplyOps = loadfile('../../lua/ops.lua')()

-- This is a hack; we hook the output to reset global state.
-- The alternative would be to add a layer of 'test classes', but for our
-- purposes, this should be OK.
local realStartTest = lu.LuaUnit.outputType.startTest
lu.LuaUnit.outputType.startTest = function( self, testName )
  redis.DATA = {}
  redis.TTL = {}

  Policy.CACHE = {}
  Account.CACHE = {}
  Utils.NOW = T0
  realStartTest(self, testName)
end
