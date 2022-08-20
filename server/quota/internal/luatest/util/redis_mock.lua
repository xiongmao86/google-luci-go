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

local redis = {
  DATA = {}
}

function redis.call(method, ...)
  if method == "HGET" then
    if arg.n ~= 2 then
      error(string.format("TEST ERROR: redis:call: HGET: wrong arg.n: %d != 2", arg.n))
    end
    local key, field = unpack(arg)
    return (redis.DATA[key] or {})[field]
  elseif method == "HSET" then
    if arg.n ~= 3 then
      error(string.format("TEST ERROR: redis:call: HSET: wrong arg.n: %d != 3", arg.n))
    end
    local key, field, value = unpack(arg)
    if type(value) ~= "string" then
      error(string.format("TEST ERROR: redis:call: HSET: bad value type: %s", type(vale)))
    end
    local hash = redis.DATA[key]
    if hash == nil then
      hash = {}
      redis.DATA[key] = hash
    end
    hash[field] = value
    return
  elseif method == "TIME" then
    return {123456789, nil}
  end
  error(string.format("TEST ERROR: redis.call unsupported method %s", method))
end

return redis
