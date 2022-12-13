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

local Account = {
  -- Account key => {
  --   key: (redis key),
  --   pb: PB go.chromium.org.luci.server.quota.Account,
  --   new: (bool),
  -- }
  CACHE = {},
}

-- TODO(iannucci) - make local references for all readonly dot-access stuff.
local math_floor = math.floor
local math_min = math.min
local math_max = math.max

local AccountPB = "go.chromium.org.luci.server.quota.quotapb.Account"

function Account:get(key)
  assert(key, "Account:get called with <nil>")
  local entry = self.CACHE[key]
  if not entry then
    local raw = redis.call("GET", key)
    entry = {
      key = key,
      -- NOTE: could keep track of if this Account needs to be written, but if
      -- we are loading it, it means that the user has elected to perform an Op
      -- on this Account. Only in rather pathological cases would this result in
      -- a total no op (no refill, Op e.g. subtracts 0 to the balance). So, we
      -- elect to just always write all loaded Accounts at the end of the update
      -- script.
    }
    if raw == nil then
      entry.pb = PB.new(AccountPB)
      entry.new = true
    else
      entry.pb = PB.unmarshal(AccountPB, raw)
      entry.new = false
    end
    setmetatable(entry, self)
    self.__index = self
    self.CACHE[key] = entry
  end
  entry:applyRefill()
  entry.pb.updated_ts = Utils.NOW
  return entry
end

function Account:applyRefill()
  -- NOTE: in this function we assume that policy has already been validated and
  -- follows all validation rules set in `policy.proto`.
  local policy = self.pb.policy
  if policy == nil then
    return
  end
  local limit = policy.limit

  local refill = policy.refill
  if refill == nil then
    return
  end

  local curBalance = self.pb.balance

  local units = refill.units
  local interval = refill.interval
  if interval == 0 then -- special case (infinity)
    assert(units > 0)  -- negative units is unsupported, see `policy.proto`.
    self.pb.balance = math_max(curBalance, limit)
    return
  end

  -- we subtract offset from all timestamps for this calculation; this has the
  -- effect of shifting midnight forwards by pushing all the timestamps
  -- backwards.
  --
  -- NOTE - Because interval and offset are defined as UTC midnight aligned
  -- seconds, we can completely ignore the nanos field in both updated_ts and
  -- NOW, since they would be obliterated by the % interval logic below anyway.
  local offset = refill.offset
  local updated_unix = self.pb.updated_ts.seconds - offset
  local now_unix = Utils.NOW.seconds - offset

  -- Intervals:  A     B     C     D
  -- Timestamps:    U          N
  --
  -- first_event_unix == B
  -- last_event_unix == C
  --
  -- num_events == 2

  -- find first refill event after updated_ts
  local first_event_unix = (updated_unix - (updated_unix % interval)) + interval
  -- find last refill event which happened before NOW
  local last_event_unix = (now_unix - (now_unix % interval))

  if last_event_unix < first_event_unix then
    return
  end

  local num_events = ((last_event_unix - first_event_unix) / interval) + 1
  -- we should always have an integer number of events
  assert(math_floor(num_events) == num_events)

  local delta = num_events * units
  if delta > 0 and curBalance < limit then
    self.pb.balance = math_min(curBalance+delta, limit)
  elseif delta < 0 and curBalance > 0 then
    self.pb.balance = math_max(curBalance+delta, 0)
  end
end

function policyRefEq(a, b)
  if a == nil and b == nil then
    return true
  end
  if a == nil and b ~= nil then
    return false
  end
  if a ~= nil and b == nil then
    return false
  end
  return a.config == b.config and a.key == b.key
end

function Account:setPolicy(policy)
  -- sets Policy on this Account, updating its policy entry and replenishing it.
  if not policyRefEq(self.pb.policy_ref, policy.policy_ref) then
    self.pb.policy = policy.pb
    self.pb.policy_ref = policy.policy_ref
    if policy.policy_ref then
      self.pb.policy_change_ts = Utils.NOW
    else
      self.pb.policy_change_ts = nil
    end
  end

  -- this account didn't exist before; set the initial value.
  if self.new then
    -- if multiple ops apply to this Account, treat the account as existing
    -- from this point on.
    self.new = false
    self.pb.balance = policy.pb.default
  end

  self:applyRefill() -- in case this policy is infinite
end

function Account:write()
  local lifetime_ms = nil
  if self.pb.policy then
    lifetime_ms = Utils.Millis(self.pb.policy.lifetime)
  end

  local raw = PB.marshal(self.pb)
  if lifetime_ms then
    redis.call('PSETEX', self.key, lifetime_ms, raw)
  else
    redis.call('SET', self.key, raw)
  end
end

return Account
