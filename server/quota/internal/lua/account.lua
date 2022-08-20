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

local Account = {
  -- Account keyidx -> {
  --   key: (redis key),
  --   value: (num),
  --   last_updated: (num), -- Not actually needed, written in write()
  --   last_refill: (num|nil),
  --   policy_key: (redis key),
  --   policy_name: (redis key),
  -- }
  CACHE = {},

  -- Currently supported version number.
  CUR_VERSION = 0,
}

function Account:get(objRef)
  return Util.HGETVersionedMsgpack("account", Account.CACHE, objRef, {Account.CUR_VERSION}, function(version, data, key, field)
    local o = {_key=key, _field=field}
    setmetatable(o, self)
    self.__index = self

    if version == nil then
      return o
    else
      o.value, o.last_updated, o.last_refill, o.policy_key, o.policy_name = unpack(data)
    end

    return o
  end)
end

function Account:setValue(value)
  self.value = value
  self._need_write = true
end

function Account:setPolicy(policy)
  -- sets policy on this Account, updating its policy entry and replenishing
  -- it.
  if not policy then
    return
  end

  self.policy_key = policy.key
  self.policy_name = policy.name

  local refill = policy.refill
  local curVal = self.value

  if curVal == nil then
    -- this account didn't exist before; set the initial value and write this
    -- account out so that it can begin the replenishment process.
    self:setValue(policy.default)
    self.last_refill = Util.NOW
    return self:write()
  elseif refill then
    -- the account exists and has a refill policy.
    if policy.refill_special ~= nil then
      -- special case, zero or infinity. clear the last_refill time and write
      -- the special value.
      self.last_refill = nil
      self:setValue(policy.refill_special)
      return self:write()
    else
      -- finite refill rate, calculate how many intervals have passed since the
      -- last update, and multiply this out with the refill units.
      local refill_intervals = math.floor((Util.NOW - self.last_refill)/refill.every_secs)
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
  if not self._need_write then
    return
  end
  self._need_write = false
  return Util.HSETVersionedMsgpack(
    self._key, self._field,
    Account.CUR_VERSION,
    {
      self.value or 0,
      Util.NOW, -- last_updated
      self.last_refill or 0,
      self.policy_key or "",
      self.policy_name or "",
    }
  )
end

return Account
