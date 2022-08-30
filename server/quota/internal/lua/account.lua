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

local Account = {
  -- Account key => {
  --   _key: (redis key),
  --   value: (num),
  --   last_updated: (num), -- Not actually needed, written in write()
  --   last_refill: (num),
  --   policy_ref: {(redis key), (str)},
  -- }
  CACHE = {},

  -- Currently supported version number.
  CUR_VERSION = 0,
}

function Account:get(key)
  assert(key, "Account.get called with <nil>")
  return Utils.GETVersionedMsgpack("account", Account.CACHE, key, {Account.CUR_VERSION}, function(version, data)
    local o = {
      _key=key,
      _lifetime_secs=0,
      value=nil,
      last_updated=0,
      last_refill=0,
      last_policy_change=0,

      policy_ref={}, -- {key, field}
      policy_raw="", -- raw encoded policy field value
      policy=nil,
    }
    setmetatable(o, self)
    self.__index = self

    if version == nil then
      return o
    else
      o.value,
      o.last_updated,
      o.last_refill,
      o.last_policy_change,
      o.policy_ref,
      o.policy_raw = unpack(data)

      if o.policy_raw ~= then
      end
    end

    return o
  end)
end

function Account:setValue(value)
  self.value = value
  self._need_write = true
end

function Account:setPolicy(policy)
  -- sets policy on this Account, updating its policy entry and replenishing it.
  self.policy = policy
  self.policy_ref = {policy._ref.key, policy._ref.field}

  self._lifetime_secs = policy.lifetime_secs

  local curVal = self.value

  local refill = policy.refill

  print("curVal", curVal)
  if curVal == nil then
    print("yarp")
    -- this account didn't exist before; set the initial value and write this
    -- account out so that it can begin the replenishment process.
    if policy.refill_special ~= nil then
      self:setValue(policy.refill_special)
    else
      self:setValue(policy.default)
    end
    if refill then
      self.last_refill = Utils.NOW
    else
      self.last_refill = 0
    end
    return self:write()

  end
  print("narp")

  if refill then
    if not self.last_refill then
      -- start the clock, but don't actually apply refill.
      self.last_refill = Utils.NOW
    end
    print("has refill")
    -- the account exists and has a refill policy.
    if policy.refill_special ~= nil then
      print("special")
      -- special case, zero or infinity. clear the last_refill time and write
      -- the special value.
      self.last_refill = Utils.NOW
      self:setValue(policy.refill_special)
    else
      if not self.last_refill then
        print("had no previous refill time")

      end
      print("not special")
      -- finite refill rate, calculate how many intervals have passed since the
      -- last update, and multiply this out with the refill units.
      local refill_intervals = math.floor((Utils.NOW - self.last_refill)/refill.every_secs)
      print("intervals:", refill_intervals)
      if refill_intervals > 0 then
        self.last_refill = self.last_refill + (refill_intervals * refill.every_secs)
        local delta = refill.units * refill_intervals
        if delta > 0 and curVal < policy.limit then
          self:setValue(math.min(curVal+delta, policy.limit))
        elseif delta < 0 and curVal > 0 then
          self:setValue(math.max(curVal+delta, 0))
        end
      end
    end
  end
end

function Account:write()
  -- Writes the account if setValue was called since the last write.
  if self._need_write == false then
    return
  end
  self._need_write = false
  self.value = self.value or 0
  return Utils.SETVersionedMsgpack(
    self._key, self._lifetime_secs,
    Account.CUR_VERSION,
    {
      self.value,
      Utils.NOW, -- last_updated
      self.last_refill,
      self.policy_ref,
    }
  )
end

return Account
