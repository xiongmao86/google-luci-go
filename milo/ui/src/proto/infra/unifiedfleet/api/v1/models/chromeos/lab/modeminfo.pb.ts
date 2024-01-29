/* eslint-disable */
import _m0 from "protobufjs/minimal";

export const protobufPackage = "unifiedfleet.api.v1.models.chromeos.lab";

/** Next Tag: 9 */
export enum ModemType {
  UNSPECIFIED = 0,
  /** UNSUPPORTED - Unsupported modem */
  UNSUPPORTED = 8,
  /** QUALCOMM_SC7180 - Qualcomm modem */
  QUALCOMM_SC7180 = 1,
  /** FIBOCOMM_L850GL - Fibocomm modem */
  FIBOCOMM_L850GL = 2,
  /** NL668 - NL668 */
  NL668 = 3,
  /** FM350 - FM350 */
  FM350 = 4,
  /** FM101 - FM101 */
  FM101 = 5,
  /** QUALCOMM_SC7280 - SC7280 */
  QUALCOMM_SC7280 = 6,
  /** EM060 - EM060 */
  EM060 = 7,
}

export function modemTypeFromJSON(object: any): ModemType {
  switch (object) {
    case 0:
    case "MODEM_TYPE_UNSPECIFIED":
      return ModemType.UNSPECIFIED;
    case 8:
    case "MODEM_TYPE_UNSUPPORTED":
      return ModemType.UNSUPPORTED;
    case 1:
    case "MODEM_TYPE_QUALCOMM_SC7180":
      return ModemType.QUALCOMM_SC7180;
    case 2:
    case "MODEM_TYPE_FIBOCOMM_L850GL":
      return ModemType.FIBOCOMM_L850GL;
    case 3:
    case "MODEM_TYPE_NL668":
      return ModemType.NL668;
    case 4:
    case "MODEM_TYPE_FM350":
      return ModemType.FM350;
    case 5:
    case "MODEM_TYPE_FM101":
      return ModemType.FM101;
    case 6:
    case "MODEM_TYPE_QUALCOMM_SC7280":
      return ModemType.QUALCOMM_SC7280;
    case 7:
    case "MODEM_TYPE_EM060":
      return ModemType.EM060;
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum ModemType");
  }
}

export function modemTypeToJSON(object: ModemType): string {
  switch (object) {
    case ModemType.UNSPECIFIED:
      return "MODEM_TYPE_UNSPECIFIED";
    case ModemType.UNSUPPORTED:
      return "MODEM_TYPE_UNSUPPORTED";
    case ModemType.QUALCOMM_SC7180:
      return "MODEM_TYPE_QUALCOMM_SC7180";
    case ModemType.FIBOCOMM_L850GL:
      return "MODEM_TYPE_FIBOCOMM_L850GL";
    case ModemType.NL668:
      return "MODEM_TYPE_NL668";
    case ModemType.FM350:
      return "MODEM_TYPE_FM350";
    case ModemType.FM101:
      return "MODEM_TYPE_FM101";
    case ModemType.QUALCOMM_SC7280:
      return "MODEM_TYPE_QUALCOMM_SC7280";
    case ModemType.EM060:
      return "MODEM_TYPE_EM060";
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum ModemType");
  }
}

/** Next Tag: 6 */
export interface ModemInfo {
  readonly type: ModemType;
  /** Equipment Identifier */
  readonly imei: string;
  /** Comma separated band numbers */
  readonly supportedBands: string;
  /** Number of SIM's present */
  readonly simCount: number;
  /** The device model cellular sub-variant. */
  readonly modelVariant: string;
}

function createBaseModemInfo(): ModemInfo {
  return { type: 0, imei: "", supportedBands: "", simCount: 0, modelVariant: "" };
}

export const ModemInfo = {
  encode(message: ModemInfo, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.type !== 0) {
      writer.uint32(8).int32(message.type);
    }
    if (message.imei !== "") {
      writer.uint32(18).string(message.imei);
    }
    if (message.supportedBands !== "") {
      writer.uint32(26).string(message.supportedBands);
    }
    if (message.simCount !== 0) {
      writer.uint32(32).int32(message.simCount);
    }
    if (message.modelVariant !== "") {
      writer.uint32(42).string(message.modelVariant);
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): ModemInfo {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseModemInfo() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 8) {
            break;
          }

          message.type = reader.int32() as any;
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.imei = reader.string();
          continue;
        case 3:
          if (tag !== 26) {
            break;
          }

          message.supportedBands = reader.string();
          continue;
        case 4:
          if (tag !== 32) {
            break;
          }

          message.simCount = reader.int32();
          continue;
        case 5:
          if (tag !== 42) {
            break;
          }

          message.modelVariant = reader.string();
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): ModemInfo {
    return {
      type: isSet(object.type) ? modemTypeFromJSON(object.type) : 0,
      imei: isSet(object.imei) ? globalThis.String(object.imei) : "",
      supportedBands: isSet(object.supportedBands) ? globalThis.String(object.supportedBands) : "",
      simCount: isSet(object.simCount) ? globalThis.Number(object.simCount) : 0,
      modelVariant: isSet(object.modelVariant) ? globalThis.String(object.modelVariant) : "",
    };
  },

  toJSON(message: ModemInfo): unknown {
    const obj: any = {};
    if (message.type !== 0) {
      obj.type = modemTypeToJSON(message.type);
    }
    if (message.imei !== "") {
      obj.imei = message.imei;
    }
    if (message.supportedBands !== "") {
      obj.supportedBands = message.supportedBands;
    }
    if (message.simCount !== 0) {
      obj.simCount = Math.round(message.simCount);
    }
    if (message.modelVariant !== "") {
      obj.modelVariant = message.modelVariant;
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<ModemInfo>, I>>(base?: I): ModemInfo {
    return ModemInfo.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<ModemInfo>, I>>(object: I): ModemInfo {
    const message = createBaseModemInfo() as any;
    message.type = object.type ?? 0;
    message.imei = object.imei ?? "";
    message.supportedBands = object.supportedBands ?? "";
    message.simCount = object.simCount ?? 0;
    message.modelVariant = object.modelVariant ?? "";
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
