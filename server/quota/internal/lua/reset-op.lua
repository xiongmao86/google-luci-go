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

local ResetOpKinds = {
  KIND_DEFAULT = 0,
  KIND_ZERO    = 1,
  KIND_LIMIT   = 2,
}

function ResetOp(accountKEYSIdx, policyRef, kind)
  local account = Account.get(AccountKEYSIdx)
  local policy = Policy.get(policyRef)

  account:setPolicy(policyRef)

  if kind == ResetOpKinds.KIND_DEFAULT then
    account:setValue(policy.default)
    return
  elseif self.kind == self.KIND_ZERO then
    account.setValue(0)
    return
  elseif self.kind == self.KIND_LIMIT then
    account.setValue(policy.limit)
    return
  end

  error(string.format("invalid ResetOp Kind: %d", self.kind))
end

return ResetOp
