local E, M = {}, {}

E["go.chromium.org.luci.common.proto.msgpackpb.Outer"] = {
  ["OUTER_SPACE"] = 0,
  [0] = "OUTER_SPACE",
  ["A"] = 1,
  [1] = "A",
  ["B"] = 2,
  [2] = "B",
}

E["go.chromium.org.luci.common.proto.msgpackpb.UnknownFields.Inner"] = {
  ["INNER_SPACE"] = 0,
  [0] = "INNER_SPACE",
  ["THING"] = 1,
  [1] = "THING",
  ["THWIP"] = 7,
  [7] = "THWIP",
}

M["go.chromium.org.luci.common.proto.msgpackpb.UnknownFields"] = {
  marshal = function(obj)
    local acc, origval, val, T = {}, nil, nil, nil
    
    val = obj["msgpackpb_data"] -- 536870911: bytes
    origval = val
    if val ~= nil then
      T = type(val)
      if T ~= "string" then
        error("field msgpackpb_data: expected string, but got "..T)
      end
      acc[536870911] = val
    end
    
    val = obj["ts"] -- 7: message
    origval = val
    if val ~= nil then
      T = type(val)
      if T ~= "table" then
        error("field ts: expected table, but got "..T)
      end
      val = val["$marshal"](val)
      acc[7] = val
    end
    
    local unknown = obj["$unknown"]
    if unknown ~= nil then
      for k, v in pairs(unknown) do acc[k] = v end
    end
    return cmsgpack.pack(acc)
  end,
  
  unmarshal = function(msgpackpb)
    local raw = cmsgpack.unpack(msgpackpb)
    local ret = {}
    -- msgpackpb_data: 536870911
    -- ts: 7
    return ret
  end,
}

M["google.protobuf.Timestamp"] = {
  marshal = function(obj)
    local acc, origval, val, T = {}, nil, nil, nil
    
    val = obj["seconds"] -- 1: int64
    origval = val
    if val ~= nil then
      T = type(val)
      if T ~= "number" then
        error("field seconds: expected number, but got "..T)
      end
      if val > 9007199254740991 then
        error("field seconds: overflows lua max integer")
      end
      if val < -9007199254740992 then
        error("field seconds: underflows lua min integer")
      end
      acc[1] = val
    end
    
    val = obj["nanos"] -- 2: int32
    origval = val
    if val ~= nil then
      T = type(val)
      if T ~= "number" then
        error("field nanos: expected number, but got "..T)
      end
      if val > 2147483647 then
        error("field nanos: overflows int32")
      end
      if val < -2147483648 then
        error("field nanos: underflows int32")
      end
      acc[2] = val
    end
    
    local unknown = obj["$unknown"]
    if unknown ~= nil then
      for k, v in pairs(unknown) do acc[k] = v end
    end
    return cmsgpack.pack(acc)
  end,
  
  unmarshal = function(msgpackpb)
    local raw = cmsgpack.unpack(msgpackpb)
    local ret = {}
    -- seconds: 1
    -- nanos: 2
    return ret
  end,
}

return {
  E = E,
  marshal = function(obj)
    return obj["$marshal"](obj)
  end,
  unmarshal = function(messageName, msgpackpb)
    return M[messageName].unmarshal(msgpackpb)
  end,
}
