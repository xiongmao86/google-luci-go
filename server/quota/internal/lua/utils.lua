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
local redis, cmsgpack, KEYS, accountPolicyNames = ...
assert(redis)
assert(cmsgpack)
assert(KEYS)
assert(accountPolicyNames)

local strsub = string.sub
assert(strsub)

local Utils = {}

-- Get the current time; We treat the script execution as atomic, so all
-- accounts will be updated at exactly the same timestamp.
Utils.NOW = tonumber(redis.call('TIME')[1])

-- Does a couple things:
--   * Checks cache to see if the ref is there and returns it if so.
--   * HGET for (ref.key, ref.field)
--   * Decodes as version .. data msgpack
--   * Checks to see if the version is supported, if not, raises an error.
--   * Calls the callback and saves the result in OBJ_CACHE.
--
-- NOTE: This the version parsing trick only works while version is <128. After
-- that it will be encoded as multiple bytes... However we're at 0 right now, so
-- someone else can figure this out later :)
--
-- Args:
--   * kind (str) - for error messages
--   * cache (table) - used to store fetched objects
--   * objRef ({keyIdx, nameIdx}) - arguments in KEYS and accountPolicyNames to HGET.
--   * allowed (list of ints) - which versions are supported by the callback.
--   * callback (fn(version, data, key, field)) - called on the decoded version
--   and unpacked data. Should return the object which will be cached for this
--   objRef. If HGET returned nil (i.e. there is no entry), calls the callback
--   with no arguments (all nil).
--
-- Returns the fetched or cached object.
function Utils.HGETVersionedMsgpack(kind, cache, objRef, allowed, callback)
  local subCache = cache[objRef.keyIdx]
  if subCache == nil then
    subCache = {}
    cache[objRef.keyIdx] = subCache
  end
  local obj = subCache[objRef.nameIdx]
  if not obj then
    local key, field = KEYS[objRef.keyIdx], accountPolicyNames[objRef.nameIdx]
    local rawData = redis.call("HGET", key, field)
    if rawData == nil then
      obj = callback(nil, nil, key, field)
    else
      local version, data = cmsgpack.unpack(strsub(rawData, 1, 1)), cmsgpack.unpack(strsub(rawData, 2))
      for _,val in ipairs(allowed) do
        if val == version then
          obj = callback(version, data, key, field)
          break
        end
      end
      if not obj then
        error(string.format("unsupported %s version: %d", kind, version))
      end
    end
    subCache[objRef.nameIdx] = obj
  end
  return obj
end

function Utils.HSETVersionedMsgpack(key, field, version, data)
  return redis.call("HSET", key, field, cmsgpack.pack(version) .. cmsgpack.pack(data))
end

return Utils
