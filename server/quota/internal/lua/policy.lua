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

-- expect to have Utils passed in
local Utils = ...
assert(Utils)

local Policy = {
  -- key => field => {
  --   _ref: (objRef),
  --
  --   default: (num),
  --   limit: (num),
  --   refill: {
  --     units: (num),
  --     every_secs: (num),
  --   },
  --   lifetime_secs: (num),
  --   refill_special: (nil, 0, or limit) -- depends on refill
  -- }
  CACHE = {},

  -- Currently supported version number.
  CUR_VERSION = 0,
}

function Policy.decode(rawPolicy)
end

function Policy:get(objRef)
  assert(objRef, "Policy:get called with <nil>")

  return Utils.HGETVersionedMsgpack("policy", Policy.CACHE, objRef, {Policy.CUR_VERSION}, function(version, data)
    if version == nil then
      error(string.format("MISSING POLICY: %s %s", objRef.key, objRef.field))
    end

    local policy = {_ref=objRef}
    setmetatable(policy, self)
    self.__index = self

    policy.default, policy.limit, policy.refill, policy.lifetime_secs = unpack(data)
    if policy.refill then
      local refill = {}
      refill.units, refill.every_secs = unpack(policy.refill)
      policy.refill = refill
      -- This also precomputes the `refill_special` field to help UpdateOp and
      -- check() later.
      if refill.every_secs == 0 then
        if refill.units > 0 then
          policy.refill_special = policy.limit
        elseif refill.units < 0 then
          policy.refill_special = 0
        else
          -- Encode 0, 0 as nil
          policy.refill = nil
        end
      end
    end

    return policy
  end)
end

function Policy:check(current, proposed)
  local limit = self.limit
  if self.refill_special ~= nil then
    -- Set the policy limit at the refill_special quantity.
    limit = self.refill_special

    -- Additionally, adjust current. Treat in-real-bounds current balances as
    -- equaling the refill_special amount (either 0 or limit).
    if current >= 0 and current <= self.limit then
      current = self.refill_special
    end
  end

  -- boring; they want to apply a new value within [0, limit]
  if proposed >= 0 and proposed <= limit then
    return -- ok
  end

  -- OK, finite refill, and outside [0, limit].
  --
  -- We allow updates which bring the account balance back towards [0, limit].
  --
  -- So, we'll allow a credit to a negative account balance, and we'll allow
  -- a debit from an overflowed account balance.
  --
  -- However we wouldn't allow making a negative balance MORE negative or an
  -- overflowed balance MORE overflowed.
  if proposed < 0 and proposed < current then
    return "underflow"
  end
  if proposed > limit and proposed > current then
    return "overflow"
  end

  return -- ok
end

function Policy:doRefill(current, prev_refill_info)
end

return Policy
