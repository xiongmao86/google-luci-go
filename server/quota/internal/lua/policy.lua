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

-- expect to have Util passed in
local Util = ...
assert(Util)

local Policy = {
  -- KEYSIdx => policyName => {
  --   key: (redis key),
  --   name: (string),
  --
  --   default: (num),
  --   limit: (num),
  --   refill: {
  --     units: (num),
  --     every_secs: (num),
  --   },
  --   refill_special: (nil, 0, or limit) -- depends on refill
  -- }
  CACHE = {},

  -- Currently supported version number.
  CUR_VERSION = 0,
}

local function Policy.get(objRef)
  return HGETVersionedMsgpack("policy", Policy.CACHE, objRef, {Policy.CUR_VERSION}, function(version, data, key, name)
    if version == nil then
      error(string.format("MISSING POLICY: %s %s", key, name))
    end

    local policy = {key: key, name: name}

    policy.default, policy.limit, policy.refill = unpack(data)
    if policy.refill then
      local refill = {}
      refill.units, refill.every_secs = unpack(policy.refill)
      policy.refill = refill
      -- This also precomputes the `refill_special` field to help UpdateOp later.
      if refill.every_secs == 0 then
        if refill.units > 0 then
          policy.refill_special = policy.limit
        elseif refill.units < 0 then
          policy.refill_special = 0
        else
          -- this is weird; the units and frequency are both zero.
          -- nomalize this.
          policy.refill = nil
        end
      end
    end
    return policy
  end)
end

return Policy
