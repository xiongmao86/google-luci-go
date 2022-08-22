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
local redis, cmsgpack, KEYS, policyNames = ...
assert(redis)
assert(cmsgpack)
assert(KEYS)
assert(policyNames)

local strsub = string.sub
assert(strsub)

local Utils = {}

-- Get the current time; We treat the script execution as atomic, so all
-- accounts will be updated at exactly the same timestamp.
Utils.NOW = tonumber(redis.call('TIME')[1])

local function processRawData(allowed, rawData, callback)
  local version, data = cmsgpack.unpack(strsub(rawData, 1, 1)), cmsgpack.unpack(strsub(rawData, 2))
  for _,val in ipairs(allowed) do
    if val == version then
      obj = callback(version, data)
      break
    end
  end
  if not obj then
    error(string.format("unsupported %s version: %d", kind, version))
  end
  return obj
end

-- Does a couple things:
--   * Checks cache to see if the key is there and returns it if so.
--   * GET for key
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
--   * key - redis key
--   * allowed (list of ints) - which versions are supported by the callback.
--   * callback (fn(version, data)) - called on the decoded version
--   and unpacked data. Should return the object which will be cached for this
--   key. If HGET returned nil (i.e. there is no entry), calls the callback
--   with no arguments (all nil).
--
-- Returns the fetched or cached object.
function Utils.GETVersionedMsgpack(kind, cache, key, allowed, callback)
  local obj = cache[key]
  if not obj then
    local rawData = redis.call("GET", key)
    if rawData == nil then
      obj = callback(nil, nil)
    else
      obj = processRawData(allowed, rawData, callback)
    end
    cache[key] = obj
  end
  return obj
end

-- Does a couple things:
--   * Checks cache to see if the ref is there and returns it if so.
--   * HGET for (ref.key, ref.field).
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
--   * ref ({key, field}) - output of ParseObjRef
--   * allowed (list of ints) - which versions are supported by the callback.
--   * callback (fn(version, data)) - called on the decoded version
--   and unpacked data. Should return the object which will be cached for this
--   ref. If HGET returned nil (i.e. there is no entry), calls the callback
--   with no arguments (all nil).
--
-- Returns the fetched or cached object.
function Utils.GETVersionedMsgpack(kind, cache, ref, allowed, callback)
  local subCache = cache[ref.key]
  if subCache == nil then
    subCache = {}
    cache[ref.key] = subCache
  end
  local obj = subCache[ref.field]
  if not obj then
    local rawData = redis.call("HGET", ref.key, ref.field)
    if rawData == nil then
      obj = callback(nil, nil)
    else
      obj = processRawData(allowed, rawData, callback)
    end
    subCache[ref.field] = obj
  end
  return obj
end

function Utils.SETVersionedMsgpack(key, exp, version, data)
  local packed = cmsgpack.pack(version) .. cmsgpack.pack(data)
  if exp == 0 then
    return redis.call("SET", key, packed)
  else
    return redis.call("SET", key, packed, "EX", exp)
  end
end

-- ParseObjRef converts a 2-long int array into:
--   {
--     key=(str) KEYS entry,
--     field=(str) policyNames entry,
--   }
--
-- If idxArry[1] == 0, this returns nil.
function Utils.ParseObjRef(idxArry)
  if idxArry[1] == 0 then
    -- this was an omitted objRef; allowed for e.g. SetOp.Policy
    return nil
  end
  local idxArryLen = #idxArry
  if idxArryLen ~= 2 then
    error(string.format("ParseObjRef: bad idxArry length: %d", idxArryLen))
  end
  return {
    key   = KEYS[idxArry[1]],
    field = policyNames[idxArry[2]],
  }
end

function Utils.WithRequestID(requestIDExpiration, callback)
  if requestIDExpiration != 0 then
    if redis.call("EXISTS", KEYS[#KEYS]) == 1 then
      return redis.status_reply("request already processed")
    end
  end

  redis.log(redis.LOG_WARNING, "doIng callback")
  local ret = callback()

  if requestIDExpiration != 0 then
    if not ret.err then
      redis.call("SET", requestIDKey, "", "EX", requestIDExpiration)
    end
  end

  return ret
end

return Utils
