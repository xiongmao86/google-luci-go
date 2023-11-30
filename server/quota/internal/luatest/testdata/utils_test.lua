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


require 'test_fixtures'

Account = G.Account
Policy = G.Policy
Utils = G.Utils

function testMillis()
  lu.assertEquals(Utils.Millis(nil), nil)

  local dur = PB.new("google.protobuf.Duration", {
    seconds = 127,
    nanos = 19304658,
  })
  lu.assertEquals(Utils.Millis(dur), 127019)
end

local UpdateAccountsInput = "go.chromium.org.luci.server.quota.quotapb.UpdateAccountsInput"
local ApplyOpsRequestFingerprint = "go.chromium.org.luci.server.quota.quotapb.ApplyOpsRequestFingerprint"
local ApplyOpsResponse = "go.chromium.org.luci.server.quota.quotapb.ApplyOpsResponse"
local OpResult = "go.chromium.org.luci.server.quota.quotapb.OpResult"

function testWithRequestIDNoKey()
  local req = PB.new(UpdateAccountsInput)

  local ret = Utils.WithRequestID(req, function()
    return PB.new("google.protobuf.Duration", {
      seconds = 100,
    }), true
  end)
  lu.assertEquals(ret, "\145d")
  lu.assertEquals(redis.DATA, {})
  lu.assertEquals(redis.TTL, {})
end

function testWithRequestIDWithKeyAndHash()
  local req = PB.new(UpdateAccountsInput, {
    request_key = "thing",
    request_key_ttl = PB.new("google.protobuf.Duration", {
      seconds = 127,
      nanos = 19304658,
    }),
    fingerprint = PB.new(ApplyOpsRequestFingerprint, {
      scheme = 1,
      hash = "i am a banana.",
    }),
  })

  local ret = Utils.WithRequestID(req, function()
    return PB.new(ApplyOpsResponse, {
      results = {
        PB.new(OpResult, {
          new_balance = 100,
        }),
      },
    }), true
  end)
  lu.assertEquals(ret, "\130\001\145\145d\004\146\001\174i am a banana.")

  lu.assertEquals(redis.DATA["thing"], {
    response="\130\001\145\145d\004\146\001\174i am a banana.",
  })
  lu.assertEquals(redis.TTL["thing"], 127019)

  local ret = Utils.WithRequestID(req, function()
    error("no! this should be deduplicated!")
  end)
  lu.assertEquals(ret, "\130\001\145\145d\004\146\001\174i am a banana.")

  req.hash = "not banana"
  local ret = Utils.WithRequestID(req, function()
    error("no! this should be deduplicated!")
  end)
  -- NOTE: cached response still has hash of 'i am a banana'
  lu.assertEquals(ret, "\130\001\145\145d\004\146\001\174i am a banana.")
end

function testWithRequestIDError()
  local req = PB.new(UpdateAccountsInput, {
    request_key = "thing",
    request_key_ttl = PB.new("google.protobuf.Duration", {
      seconds = 127,
      nanos = 19304658,
    }),
    fingerprint = PB.new(ApplyOpsRequestFingerprint, {
      scheme = 1,
      hash = "i am a banana.",
    }),
  })

  local ret = Utils.WithRequestID(req, function()
    return PB.new(ApplyOpsResponse, {
      results = {
        PB.new(OpResult, {
          new_balance = 100,
        }),
      },
    }), false
  end)
  lu.assertEquals(ret, "\130\001\145\145d\004\146\001\174i am a banana.")
  lu.assertEquals(redis.DATA, {})
  lu.assertEquals(redis.TTL, {})
end

return lu.LuaUnit.run("-v")
