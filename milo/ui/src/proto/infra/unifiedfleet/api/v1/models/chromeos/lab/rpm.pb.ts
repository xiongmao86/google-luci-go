/* eslint-disable */
import _m0 from "protobufjs/minimal";

export const protobufPackage = "unifiedfleet.api.v1.models.chromeos.lab";

/**
 * Remote power management info.
 * Next Tag: 3
 */
export interface OSRPM {
  readonly powerunitName: string;
  readonly powerunitOutlet: string;
}

function createBaseOSRPM(): OSRPM {
  return { powerunitName: "", powerunitOutlet: "" };
}

export const OSRPM = {
  encode(message: OSRPM, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.powerunitName !== "") {
      writer.uint32(10).string(message.powerunitName);
    }
    if (message.powerunitOutlet !== "") {
      writer.uint32(18).string(message.powerunitOutlet);
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): OSRPM {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseOSRPM() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.powerunitName = reader.string();
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.powerunitOutlet = reader.string();
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): OSRPM {
    return {
      powerunitName: isSet(object.powerunitName) ? globalThis.String(object.powerunitName) : "",
      powerunitOutlet: isSet(object.powerunitOutlet) ? globalThis.String(object.powerunitOutlet) : "",
    };
  },

  toJSON(message: OSRPM): unknown {
    const obj: any = {};
    if (message.powerunitName !== "") {
      obj.powerunitName = message.powerunitName;
    }
    if (message.powerunitOutlet !== "") {
      obj.powerunitOutlet = message.powerunitOutlet;
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<OSRPM>, I>>(base?: I): OSRPM {
    return OSRPM.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<OSRPM>, I>>(object: I): OSRPM {
    const message = createBaseOSRPM() as any;
    message.powerunitName = object.powerunitName ?? "";
    message.powerunitOutlet = object.powerunitOutlet ?? "";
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
