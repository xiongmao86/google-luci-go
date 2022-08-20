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

-- expect to have Account and Policy passed in
local Account, Policy = ...
assert(Account)
assert(Policy)

local function UpdateOp(accountKEYSIdx, policyRef, delta, overflowOK)
  local account = Account.get(AccountKEYSIdx)
  local policy = Policy.get(policyRef)

  account:setPolicy(policyRef)

  -- handle accounts with pegged quota (always 0 or always limit)
  if account.policy and account.policy.refill_special != nil then
    local lim = account.policy.refill_special
    if lim > 0 then
      -- infinite quota, can always subtract from it, but not add to it.
      if delta <= 0 then
        account:setValue(account.value)
        return
      end
      return "overflow"
    else
      -- zero quota, can always add to it, but not subtract from it.
      if delta >= 0 then
        account:setValue(account.value)
        return
      end
      return "underflow"
    end
  end

  -- accounts with finite refill criteria
  local proposed = account.value + delta

  -- We allow deltas which bring the account balance back towards (0, limit).
  --
  -- So, we'll allow a credit to a negative account balance, and we'll allow
  -- a debit from an overflowed account balance.
  --
  -- However (unless specifically overridden with an allow* modifiier) we
  -- wouldn't allow making a negative balance MORE negative or an overflowed
  -- balance MORE overflowed.
  if proposed < 0 and (delta < 0 or not overflowOK) then
    return "underflow"
  elseif proposed > limit and (delta > 0 or not overflowOK) then
    return "overflow"
  end

  account:setValue(proposed)
end

return UpdateOp
