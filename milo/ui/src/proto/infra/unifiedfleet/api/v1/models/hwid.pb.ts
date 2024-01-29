/* eslint-disable */
import _m0 from "protobufjs/minimal";

export const protobufPackage = "unifiedfleet.api.v1.models";

/** The response message for `HwidService.GetDutLabel`. */
export interface GetDutLabelResponse {
  /** The DUT labels decoded from the HWID string. */
  readonly dutLabel: DutLabel | undefined;
}

/**
 * A set of labels representing the features of the device, can be revealed
 * by decoding the HWID string.
 */
export interface DutLabel {
  /** Possible labels in the labels field. */
  readonly possibleLabels: readonly string[];
  /** NOLINT */
  readonly labels: readonly DutLabel_Label[];
}

/** All labels extracted from the HWID string. */
export interface DutLabel_Label {
  /** Name of the label, will always exist in the field of `possible_labels`. */
  readonly name: string;
  /** The value of this label. */
  readonly value: string;
}

export interface HwidData {
  readonly sku: string;
  readonly variant: string;
  readonly hwid: string;
  readonly dutLabel: DutLabel | undefined;
}

function createBaseGetDutLabelResponse(): GetDutLabelResponse {
  return { dutLabel: undefined };
}

export const GetDutLabelResponse = {
  encode(message: GetDutLabelResponse, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.dutLabel !== undefined) {
      DutLabel.encode(message.dutLabel, writer.uint32(10).fork()).ldelim();
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): GetDutLabelResponse {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseGetDutLabelResponse() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.dutLabel = DutLabel.decode(reader, reader.uint32());
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): GetDutLabelResponse {
    return { dutLabel: isSet(object.dutLabel) ? DutLabel.fromJSON(object.dutLabel) : undefined };
  },

  toJSON(message: GetDutLabelResponse): unknown {
    const obj: any = {};
    if (message.dutLabel !== undefined) {
      obj.dutLabel = DutLabel.toJSON(message.dutLabel);
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<GetDutLabelResponse>, I>>(base?: I): GetDutLabelResponse {
    return GetDutLabelResponse.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<GetDutLabelResponse>, I>>(object: I): GetDutLabelResponse {
    const message = createBaseGetDutLabelResponse() as any;
    message.dutLabel = (object.dutLabel !== undefined && object.dutLabel !== null)
      ? DutLabel.fromPartial(object.dutLabel)
      : undefined;
    return message;
  },
};

function createBaseDutLabel(): DutLabel {
  return { possibleLabels: [], labels: [] };
}

export const DutLabel = {
  encode(message: DutLabel, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    for (const v of message.possibleLabels) {
      writer.uint32(10).string(v!);
    }
    for (const v of message.labels) {
      DutLabel_Label.encode(v!, writer.uint32(18).fork()).ldelim();
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): DutLabel {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseDutLabel() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.possibleLabels.push(reader.string());
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.labels.push(DutLabel_Label.decode(reader, reader.uint32()));
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): DutLabel {
    return {
      possibleLabels: globalThis.Array.isArray(object?.possibleLabels)
        ? object.possibleLabels.map((e: any) => globalThis.String(e))
        : [],
      labels: globalThis.Array.isArray(object?.labels) ? object.labels.map((e: any) => DutLabel_Label.fromJSON(e)) : [],
    };
  },

  toJSON(message: DutLabel): unknown {
    const obj: any = {};
    if (message.possibleLabels?.length) {
      obj.possibleLabels = message.possibleLabels;
    }
    if (message.labels?.length) {
      obj.labels = message.labels.map((e) => DutLabel_Label.toJSON(e));
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<DutLabel>, I>>(base?: I): DutLabel {
    return DutLabel.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<DutLabel>, I>>(object: I): DutLabel {
    const message = createBaseDutLabel() as any;
    message.possibleLabels = object.possibleLabels?.map((e) => e) || [];
    message.labels = object.labels?.map((e) => DutLabel_Label.fromPartial(e)) || [];
    return message;
  },
};

function createBaseDutLabel_Label(): DutLabel_Label {
  return { name: "", value: "" };
}

export const DutLabel_Label = {
  encode(message: DutLabel_Label, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.name !== "") {
      writer.uint32(10).string(message.name);
    }
    if (message.value !== "") {
      writer.uint32(18).string(message.value);
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): DutLabel_Label {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseDutLabel_Label() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.name = reader.string();
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.value = reader.string();
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): DutLabel_Label {
    return {
      name: isSet(object.name) ? globalThis.String(object.name) : "",
      value: isSet(object.value) ? globalThis.String(object.value) : "",
    };
  },

  toJSON(message: DutLabel_Label): unknown {
    const obj: any = {};
    if (message.name !== "") {
      obj.name = message.name;
    }
    if (message.value !== "") {
      obj.value = message.value;
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<DutLabel_Label>, I>>(base?: I): DutLabel_Label {
    return DutLabel_Label.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<DutLabel_Label>, I>>(object: I): DutLabel_Label {
    const message = createBaseDutLabel_Label() as any;
    message.name = object.name ?? "";
    message.value = object.value ?? "";
    return message;
  },
};

function createBaseHwidData(): HwidData {
  return { sku: "", variant: "", hwid: "", dutLabel: undefined };
}

export const HwidData = {
  encode(message: HwidData, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.sku !== "") {
      writer.uint32(10).string(message.sku);
    }
    if (message.variant !== "") {
      writer.uint32(18).string(message.variant);
    }
    if (message.hwid !== "") {
      writer.uint32(26).string(message.hwid);
    }
    if (message.dutLabel !== undefined) {
      DutLabel.encode(message.dutLabel, writer.uint32(34).fork()).ldelim();
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): HwidData {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseHwidData() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.sku = reader.string();
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.variant = reader.string();
          continue;
        case 3:
          if (tag !== 26) {
            break;
          }

          message.hwid = reader.string();
          continue;
        case 4:
          if (tag !== 34) {
            break;
          }

          message.dutLabel = DutLabel.decode(reader, reader.uint32());
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): HwidData {
    return {
      sku: isSet(object.sku) ? globalThis.String(object.sku) : "",
      variant: isSet(object.variant) ? globalThis.String(object.variant) : "",
      hwid: isSet(object.hwid) ? globalThis.String(object.hwid) : "",
      dutLabel: isSet(object.dutLabel) ? DutLabel.fromJSON(object.dutLabel) : undefined,
    };
  },

  toJSON(message: HwidData): unknown {
    const obj: any = {};
    if (message.sku !== "") {
      obj.sku = message.sku;
    }
    if (message.variant !== "") {
      obj.variant = message.variant;
    }
    if (message.hwid !== "") {
      obj.hwid = message.hwid;
    }
    if (message.dutLabel !== undefined) {
      obj.dutLabel = DutLabel.toJSON(message.dutLabel);
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<HwidData>, I>>(base?: I): HwidData {
    return HwidData.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<HwidData>, I>>(object: I): HwidData {
    const message = createBaseHwidData() as any;
    message.sku = object.sku ?? "";
    message.variant = object.variant ?? "";
    message.hwid = object.hwid ?? "";
    message.dutLabel = (object.dutLabel !== undefined && object.dutLabel !== null)
      ? DutLabel.fromPartial(object.dutLabel)
      : undefined;
    return message;
  },
};

type Builtin = Date | Function | Uint8Array | string | number | boolean | undefined;

export type DeepPartial<T> = T extends Builtin ? T
  : T extends globalThis.Array<infer U> ? globalThis.Array<DeepPartial<U>>
  : T extends ReadonlyArray<infer U> ? ReadonlyArray<DeepPartial<U>>
  : T extends {} ? { [K in keyof T]?: DeepPartial<T[K]> }
  : Partial<T>;

type KeysOfUnion<T> = T extends T ? keyof T : never;
export type Exact<P, I extends P> = P extends Builtin ? P
  : P & { [K in keyof P]: Exact<P[K], I[K]> } & { [K in Exclude<keyof I, KeysOfUnion<P>>]: never };

function isSet(value: any): boolean {
  return value !== null && value !== undefined;
}
