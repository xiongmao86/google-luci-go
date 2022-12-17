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

-- expect these to be passed in
local PB = ...
assert(PB)

local redis = redis

local Utils = {}

-- Get the current time; We treat the script execution as atomic, so all
-- accounts will be updated at exactly the same timestamp.
local nowRaw = redis.call('TIME')
Utils.NOW = PB.new('google.protobuf.Timestamp', {
  seconds = tonumber(nowRaw[1]),
  nanos = tonumber(nowRaw[2]) * 1000000,
})

function Utils.Millis(duration)
  if duration == nil then
    return nil
  end
  return duration.seconds * 1000 + duration.nanos / 1000000
end

function Utils.WithRequestID(req, callback)
  local req_id_key = req.request_key

  if req_id_key ~= "" then
    local hash_scheme, hash, request = redis.call(
       "HMGET", req_id_key, "hash_scheme", "hash", "response")
    if scheme ~= nil then
      if req.hash_scheme ~= hash_scheme then
        -- hash scheme mismatch; just return the response
        return response
      elseif req.hash_scheme == hash_scheme and req.hash == hash then
        -- hash match; return response.
        return response
      else
        return redis.error_reply('REQUEST_HASH')
      end
    end
  end

  -- either there was no request_key, or this is the first call.
  local ret = callback()

  local response = PB.marshal(ret)

  if req_id_key ~= "" then
    redis.call(
      "HSET", req_id_key,
      "hash_scheme", req.hash_scheme,
      "hash", req.hash,
      "response", response
    )
    redis.call("PEXPIRE", req_id_key, Utils.Millis(req.request_key_ttl), "GT")
  end

  return redis.status_reply(response)
end

local Errors = {}
for k in pairs(PB.E["go.chromium.org.luci.server.quota.quotapb.OpError.Status"]) do
  if type(k) == "string" then
    if k == "UNDERFLOW" or k == "OVERFLOW" then
      Errors[k] = function(balance)
        error(PB.new("go.chromium.org.luci.server.quota.quotapb.OpError", {
          status = k,
          balance = balance,
        }))
      end
    elseif k == "UNKNOWN" then
      Errors[k] = function(info)
        error(PB.new("go.chromium.org.luci.server.quota.quotapb.OpError", {
          status = k,
          info = info,
        }))
      end
    else
      Errors[k] = function(info)
        error(PB.new("go.chromium.org.luci.server.quota.quotapb.OpError", {
          status = k,
        }))
      end
    end
  end
end
Utils.Errors = Errors

return Utils
