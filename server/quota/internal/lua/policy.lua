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

-- expect to have PB and Utils passed in
local PB, Utils = ...
assert(PB)
assert(Utils)

local Policy = {
  -- config => key => {
  --   policy_ref: PB go.chromium.org.luci.server.quota.PolicyRef,
  --   pb: PB go.chromium.org.luci.server.quota.Policy,
  -- }
  CACHE = {},
}

local PolicyPB = "go.chromium.org.luci.server.quota.quotapb.Policy"
local PolicyRefPB = "go.chromium.org.luci.server.quota.quotapb.PolicyRef"

local FAIL_UNKNOWN_POLICY = {
  code = PB.E["go.chromium.org.luci.server.quota.quotapb.OpStatus"]["FAIL_UNKNOWN_POLICY"],
}

function Policy:get(policy_ref)
  assert(policy_ref ~= nil, "Policy:get called with <nil>")

  local configkey = policy_ref.config
  local policykey = policy_ref.key

  local configTable = Policy.CACHE[configkey]
  if not configTable then
    configTable = {}
    Policy.CACHE[configkey] = configTable
  end

  local entry = configTable[policykey]
  if not entry then
    local raw = redis.call("HGET", configkey, policykey)
    if raw == nil then
      error(FAIL_UNKNOWN_POLICY)
    end
    entry = {
      policy_ref = policy_ref,
      pb = PB.unmarshal(PolicyPB, raw),
    }
    setmetatable(entry, self)
    self.__index = self
    configTable[policykey] = entry
  end
  return entry
end

function Policy:check(current, proposed)
  local limit = self.pb.limit

  -- Infinite refill.
  --
  -- We always treat current as if it == limit, but all other calculations are
  -- the same.
  if self.pb.refill ~= nil and self.pb.refill.interval == 0 then
    assert(self.pb.refill.units > 0)
    current = limit
  end

  -- They want to apply a new value within [0, limit]
  if proposed >= 0 and proposed <= limit then
    return -- ok
  end

  -- OK, finite refill (including none), and outside [0, limit].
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

return Policy
