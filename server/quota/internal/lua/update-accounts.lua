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

-- Updates multiple quota accounts in one go.
--
-- See quota.go:Adjust for the input spec for this script.
--
-- The go generate in this directory runs a "compiler" which expands the
-- loadfiles to generate a redis-compatible output.

redis.log(redis.LOG_WARNING, "mawp?")

local scriptArg = cmsgpack.unpack(ARGV[1])
local policyNames = scriptArg[2]
local Utils = loadfile('utils.lua')(redis, cmsgpack, KEYS, policyNames)

redis.log(redis.LOG_WARNING, "heyo")

return Utils.WithRequestID(scriptArg[1], function()
  redis.log(redis.LOG_WARNING, "doin' stuff")
  local Policy = loadfile('policy.lua')(Utils)
  local Account = loadfile('account.lua')(Utils)
  local ApplyOps = loadfile('ops.lua')

  local errors = ApplyOps(scriptArg[3])
  if errors then
    -- NOTE: It would be possible to serialize `errors` here to give the Go code
    -- more context. For future reference, redis.error_reply seems to be NULL
    -- sensitive (i.e. msgpack data could be truncated), but returning a raw
    -- string is not.
    return "OPERR"
  end
  return redis.status_reply("OK")
end)
