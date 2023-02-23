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

local Errors = Utils.Errors

local Account = {
  -- Account key => {
  --   key: (redis key),
  --   pb: PB go.chromium.org.luci.server.quota.Account,
  --   new: (bool),
  -- }
  CACHE = {},
}

-- TODO(iannucci) - make local references for all readonly dot-access stuff?
local math_floor = math.floor
local math_min = math.min
local math_max = math.max

local NOW = Utils.NOW
local redis_call = redis.call

local AccountPB = "go.chromium.org.luci.server.quota.quotapb.Account"

function Account:get(key)
  assert(key, "Account:get called with <nil>")
  local entry = Account.CACHE[key]
  if not entry then
    local raw = redis_call("GET", key)
    entry = {
      key = key,
      -- NOTE: could keep track of whether this Account needs to be written, but
      -- if we are loading it, it means that the user has elected to perform an
      -- Op on this Account. Only in rather pathological cases would this result
      -- in a total no op (no refill, Op e.g. subtracts 0 to the balance). So,
      -- we elect to just always write all loaded Accounts at the end of the
      -- update script.
    }
    if not raw then
      entry.pb = PB.new(AccountPB, {
        -- This Account will be created, so it's updated_ts is NOW.
        updated_ts = NOW,
      })
      entry.new = true
    else
      entry.pb = PB.unmarshal(AccountPB, raw)
      entry.new = false
    end
    setmetatable(entry, self)
    self.__index = self
    self.CACHE[key] = entry

    -- The entry was not new; it may have some refill policy to apply.
    --
    -- We set updated_ts here and not in applyRefill because the way refill is
    -- defined; We do the refill, under the existing policy, exactly once when
    -- the Account is loaded. Note that the existing policy could be missing,
    -- infinite, or just a regular refill policy. In ALL of those cases, we want
    -- any future policy application which happens in this invocation to
    -- calculate vs NOW, not vs any previous updated_ts time.
    --
    -- We could move this to applyRefill... but here it is a clearer indicator
    -- that NO applyRefill calls (e.g. in the case of applying an infinite
    -- refill policy via an Op) in this process will use any previous
    -- updated_ts.
    --
    -- You will note that updated_ts is only ever set to NOW in this whole
    -- program, and both of those assignments happen here, in this constructor.
    if not entry.new then
      entry:applyRefill()
      entry.pb.updated_ts = NOW
    end
  end
  return entry
end

local RELATIVE_TO_CURRENT_BALANCE = "CURRENT_BALANCE"
local RELATIVE_TO_DEFAULT = "DEFAULT"
local RELATIVE_TO_LIMIT = "LIMIT"
local RELATIVE_TO_ZERO = "ZERO"

-- isInfiniteRefill determines if the policy has a refill policy, and if so, if
-- it is infinite.
--
-- An infinite policy is one where the `interval` (i.e. how frequently `units`
-- apply is 0) and `units` is positive. This is because the policy would
-- logically fill the account at a rate of `units / interval` (thus answering
-- the age-old question of what happens when you divide by zero).
--
-- Technically this could extend to a 0 interval with negative units, but this
-- is better expressed as a policy with a limit of 0.
local isInfiniteRefill = function(policy)
  if not policy.refill then
    return false
  end

  if policy.refill.interval ~= 0 then
    return false
  end

  if policy.refill.units <= 0 then
    Errors.UNKNOWN("invalid infinite policy")
  end

  return true
end

local opts = PB.E["go.chromium.org.luci.server.quota.quotapb.Op.Options"]
local IGNORE_POLICY_BOUNDS = opts.IGNORE_POLICY_BOUNDS
local DO_NOT_CAP_PROPOSED = opts.DO_NOT_CAP_PROPOSED

function Account:applyOp(op)
  -- If there is a policy_ref attempt to set the policy.
  if op.policy_ref ~= nil then
    self:setPolicy(Policy.get(op.policy_ref))
  end

  local relative_to = op.relative_to

  local pb = self.pb
  local policy = pb.policy

  if policy ~= nil then
    local proposed = nil
    local limit = policy.limit
    local current = pb.balance

    if relative_to == RELATIVE_TO_ZERO then
      proposed = op.delta
    elseif relative_to == RELATIVE_TO_CURRENT_BALANCE then
      proposed = current + op.delta
    elseif relative_to == RELATIVE_TO_LIMIT then
      proposed = limit + op.delta
    elseif relative_to == RELATIVE_TO_DEFAULT then
      proposed = policy.default + op.delta
    else
      Errors.UNKNOWN("invalid `relative_to` value: "..op.relative_to)
    end

    -- this weird construction checks if the bit is set in options.
    local options = op.options
    local ignore_bounds = (options/IGNORE_POLICY_BOUNDS)%2 >= 1
    local no_cap = (options/DO_NOT_CAP_PROPOSED)%2 >= 1

    if ignore_bounds and no_cap then
      Errors.UNKNOWN("IGNORE_POLICY_BOUNDS and DO_NOT_CAP_PROPOSED both set")
    end

    if ignore_bounds then
      pb.balance = proposed
      return
    end

    if not no_cap then
      proposed = math_min(proposed, limit)
    end

    local infinite = isInfiniteRefill(policy)

    -- They want to apply a new value within [0, limit]
    if proposed >= 0 and proposed <= limit then
      if infinite then
        -- In this case they wanted to set a value between [0, limit], but
        -- because the policy is 'infinite', any such value would be
        -- 'immediately' replenished. To make working with multiple operations
        -- for the same account easier, we immediately apply that policy now.
        pb.balance = limit
      else
        pb.balance = proposed
      end
      return -- ok
    end

    -- OK, now the proposed value is outside [0, limit].
    --
    -- We allow updates which bring the account balance back towards [0, limit].
    -- That is, we allow a credit to a negative account balance, and we allow
    -- a debit from an overflowed account balance.
    --
    -- However we wouldn't allow making a negative balance MORE negative or an
    -- overflowed balance MORE overflowed.
    --
    -- NOTE: Even with an infinite refill policy, you are not allowed to reduce
    -- the balance below 0 without UNDERFLOW-ing.
    if proposed < 0 and proposed < current then
      Errors.UNDERFLOW(current)
    end
    if proposed > limit and proposed > current then
      Errors.OVERFLOW(current)
    end
    pb.balance = proposed
    return
  end

  -- no policy!
  if relative_to == RELATIVE_TO_ZERO then
    pb.balance = op.delta
  elseif relative_to == RELATIVE_TO_CURRENT_BALANCE then
    if self.new then
      Errors.MISSING_ACCOUNT()
    end
    pb.balance = pb.balance + op.delta
  else
    Errors.POLICY_REQUIRED()
  end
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

  if isInfiniteRefill(policy) then
    self.pb.balance = math_max(curBalance, limit)
    return
  end

  local units = refill.units
  local interval = refill.interval

  -- we subtract offset from all timestamps for this calculation; this has the
  -- effect of shifting midnight forwards by pushing all the timestamps
  -- backwards.
  --
  -- NOTE - Because interval and offset are defined as UTC midnight aligned
  -- seconds, we can completely ignore the nanos field in both updated_ts and
  -- NOW, since they would be obliterated by the % interval logic below anyway.
  local offset = refill.offset
  local updated_unix = self.pb.updated_ts.seconds - offset
  local now_unix = NOW.seconds - offset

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

local policyRefEq = function(a, b)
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
  if policy then
    -- sets Policy on this Account, updating its policy entry and replenishing it.
    if not policyRefEq(self.pb.policy_ref, policy.policy_ref) then
      self.pb.policy = policy.pb
      self.pb.policy_ref = policy.policy_ref
      self.pb.policy_change_ts = NOW
    end

    -- this account didn't exist before; set the initial value.
    if self.new then
      -- if multiple ops apply to this Account, treat the account as existing
      -- from this point on.
      self.new = false
      self.pb.balance = policy.pb.default
    end

    self:applyRefill() -- in case this policy is infinite, this will set the balance to limit.
  else
    -- explicitly unset the policy; no further action is needed.
    self.pb.policy = nil
    self.pb.policy_ref = nil
    self.pb.policy_change_ts = NOW
  end
end

function Account:write()
  local lifetime_ms = nil
  if self.pb.policy then
    lifetime_ms = Utils.Millis(self.pb.policy.lifetime)
  end

  local raw = PB.marshal(self.pb)
  if lifetime_ms then
    redis_call('SET', self.key, raw, 'PX', lifetime_ms)
  else
    redis_call('SET', self.key, raw)
  end
end

function Account.ApplyOps(oplist)
  local ret = PB.new("go.chromium.org.luci.server.quota.quotapb.ApplyOpsResponse")
  local allOK = true
  for i, op in ipairs(oplist) do
    local account = Account:get(op.account_ref)
    local ok, err = pcall(account.applyOp, account, op)
    if not ok then
      allOK = false
      if type(err) == "table" and err["$type"] == Utils.OpErrorType then
        ret.errors[i-1] = err
      else
        ret.errors[i-1] = PB.new(Utils.OpErrorType, {
          status = "UNKNOWN",
          info = tostring(err),
        })
      end
    else
      ret.balances[i] = account.pb.balance
    end
  end
  if allOK then
    for key, account in pairs(Account.CACHE) do
      account:write()
    end
    ret.originally_set = NOW
  else
    ret.balances = {}
  end
  return ret
end

return Account
