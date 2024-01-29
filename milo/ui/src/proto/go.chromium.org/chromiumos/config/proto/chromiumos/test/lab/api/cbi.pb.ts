/* eslint-disable */
import _m0 from "protobufjs/minimal";

export const protobufPackage = "chromiumos.test.lab.api";

/**
 * CBI (CROS Board Info) contains hardware identifiers stored in
 * EEPROM on the DUT (go/cros-board-info, go/cbi-auto-recovery-dd)
 */
export interface Cbi {
  /**
   * All CBI contents stored on the DUT (Up to 256 bytes represented
   * in hex format "0x43 0x42 0x49 00 0xff...") as read directly from the DUT
   * using the `ectool i2cxfer` utility.
   */
  readonly rawContents: string;
}

function createBaseCbi(): Cbi {
  return { rawContents: "" };
}

export const Cbi = {
  encode(message: Cbi, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.rawContents !== "") {
      writer.uint32(10).string(message.rawContents);
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): Cbi {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseCbi() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.rawContents = reader.string();
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): Cbi {
    return { rawContents: isSet(object.rawContents) ? globalThis.String(object.rawContents) : "" };
  },

  toJSON(message: Cbi): unknown {
    const obj: any = {};
    if (message.rawContents !== "") {
      obj.rawContents = message.rawContents;
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<Cbi>, I>>(base?: I): Cbi {
    return Cbi.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<Cbi>, I>>(object: I): Cbi {
    const message = createBaseCbi() as any;
    message.rawContents = object.rawContents ?? "";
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
