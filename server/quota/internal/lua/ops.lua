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

local unpack = table.unpack or unpack

local function UpdateOp(account, delta, ignorePolicyBounds)
  if not account.policy then
    return "need_policy"
  end

  local proposed = account.value + delta

  if not ignorePolicyBounds then
    local err = account.policy:check(account.value, proposed)
    if err then
      return err
    end
  end

  if account.policy.refill_special ~= nil then
    -- the account has infinite refill/drain, just leave the balance alone, but
    -- we still need to mark the account as writable.
    proposed = account.value
  end

  account:setValue(proposed)
end

local ResetOpKinds = {
  KIND_DEFAULT = 0,
  KIND_LIMIT   = 1,
}

local function ResetOp(account, kind)
  if not account.policy then
    return "need_policy"
  end

  if kind == ResetOpKinds.KIND_DEFAULT then
    account:setValue(account.policy.default)
  elseif self.kind == self.KIND_LIMIT then
    account:setValue(account.policy.limit)
  else
    error(string.format("invalid ResetOp Kind: %d", self.kind))
  end
end


local function SetOp(account, value, ignorePolicyBounds)
  if not ignorePolicyBounds then
    if not account.policy then
      return "need_policy"
    end
    local err = account.policy:check(account.value, proposed)
    if err then
      return err
    end
  end
  account:setValue(value)
end

local parseTable = {
  [0] = UpdateOp,
  [1] = ResetOp,
  [2] = SetOp,
}

-- Iterates through a raw ops list, applying them to Accounts.
--
-- The opList looks like
--
--    {
--      {parseTableIdx, {accountKey, policyRef, opArgs...}}
--      ...,
--    }
--
-- Returns a map of opList index to error, or nil if there were no errors.
local function ApplyOps(opList)
  local errors = {}
  for opIdx,op in ipairs(opList) do
    local opType, opArgs = unpack(opList[opIdx])

    local fn = parseTable[opType]
    if fn == nil then
      error(string.format("Bad operation type: %d", opType))
    end
    local account = Account:get(KEYS[opArgs[1]])

    local policyRef = Utils.ParseObjRef(opArgs[2])
    if policyRef then
      account:setPolicy(Policy:get(policyRef))
    end

    local err = fn(account, unpack(opArgs, 3))
    if err ~= nil then
      errors[opIdx] = err
    end
  end

  -- if we had errors, then return them.
  if next(errors) ~= nil then
    return errors
  end

  -- Otherwise, write all the accounts. Note that duplicated accounts will only be
  -- written once, and they already internally have the correct accumulation of
  -- all operations.
  for _, account in pairs(Account.CACHE) do
    account:write()
  end
end

return ApplyOps
