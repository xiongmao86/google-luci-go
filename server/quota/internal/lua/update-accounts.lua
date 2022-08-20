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

local function main(KEYS, ARGV)
  -- First check to see if the request has already been processed.
  local requestIDKey = KEYS[#KEYS]
  if redis.call("EXISTS", requestIDKey) == 1 then
    return redis.status_reply("request already processed")
  end

  -- Ok, the requestIDKey still exists, so we're 'it'.
  --
  -- Start by unpacking all our args.
  local scriptArg = cmsgpack.unpack(ARGV[1])
  local requestIDExpiration = scriptArg[1]
  local accountPolicyNames = scriptArg[2]
  local ops = scriptArg[3]

  -- The go generate in this directory runs a "compiler" which expands the
  -- loadfiles.
  local Util = loadfile('utils.lua')(redis, cmsgpack, KEYS, accountPolicyNames)
  local Policy = loadfile('policy.lua')(redis, Util)
  local Account = loadfile('account.lua')(redis, Util)
  local UpdateOp = loadfile('update-op.lua')(Account, Policy)
  local SetOp = loadfile('set-op.lua')(Account, Policy)
  local ResetOp = loadfile('reset-op.lua')(Account, Policy)

  -- errors is a map of input-account-index (0-based) -> error message
  local errors = {}

  local parseTable = {
    0: UpdateOp,
    1: ResetOp,
    2: SetOp,
  }

  -- Iterate through all accounts+ops and calculate toSet and errors.
  local unpack = table.unpack or unpack
  for opIdx,op in ipairs(ops) do
    local op = ops[opIdx]
    local fn = parseTable[op[1]]
    if not fn then
      return redis.error_reply(string.format("ERROR: Bad operation type: %d", ops[opIdx]))
    end
    local err = fn(unpack(op[2]))
    if err then
      errors[opIdx] = err
    end
  end

  -- if we had errors, then return them.
  if next(errors) != nil then
    return redis.error_reply(cmsgpack.pack(errors))
  end

  -- Otherwise, write all the accounts. Note that duplicated accounts will only be
  -- written once, and they already internally have the correct accumulation of
  -- all operations.
  for _, account in ipairs(Account.CACHE) do
    account:write()
  end

  -- finally, set the requestID; No value is needed.
  redis.call("SETEX", requestIDKey, requestIDExpiration, "")

  return redis.status_reply("OK")
end

if _G["LUCI_TEST_MODE"] then
  return main
else
  return main(KEYS, ARGV)
end
