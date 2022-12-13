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
local KEYS = KEYS

local Utils = {}

-- Get the current time; We treat the script execution as atomic, so all
-- accounts will be updated at exactly the same timestamp.
local nowRaw = redis.call('TIME')
Utils.NOW = PB.new('google.protobuf.Timestamp')
Utils.NOW.seconds = tonumber(nowRaw[1])
Utils.NOW.nanos = tonumber(nowRaw[2]) * 1000000

function Utils.WithRequestID(req_id, req_id_ttl, callback)
  local req_id_key = ""

  if req_id then
    req_id_key = KEYS[#KEYS]
    if redis.call("EXISTS", req_id_key) == 1 then
      return redis.status_reply("request already processed")
    end
  end

  local ret = callback()

  if req_id and not ret.err then
    redis.call("PSETEX", req_id_key, Utils.Millis(req_id_ttl), "")
  end

  return ret
end

function Utils.Millis(duration)
  if duration == nil then
    return nil
  end
  return duration.seconds * 1000 + duration.nanos / 1000000
end

return Utils
