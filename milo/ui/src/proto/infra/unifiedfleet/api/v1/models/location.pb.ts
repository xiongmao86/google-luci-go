/* eslint-disable */
import _m0 from "protobufjs/minimal";

export const protobufPackage = "unifiedfleet.api.v1.models";

/**
 * Lab refers to the different Labs under chrome org
 * More labs to be added later if needed
 * Next tag: 12
 */
export enum Lab {
  UNSPECIFIED = 0,
  CHROME_ATLANTA = 1,
  CHROMEOS_SANTIAM = 2,
  CHROMEOS_DESTINY = 3,
  CHROMEOS_PROMETHEUS = 4,
  CHROMEOS_ATLANTIS = 5,
  CHROMEOS_LINDAVISTA = 6,
  DATACENTER_ATL97 = 7,
  DATACENTER_IAD97 = 8,
  DATACENTER_MTV96 = 9,
  DATACENTER_MTV97 = 10,
  DATACENTER_FUCHSIA = 11,
}

export function labFromJSON(object: any): Lab {
  switch (object) {
    case 0:
    case "LAB_UNSPECIFIED":
      return Lab.UNSPECIFIED;
    case 1:
    case "LAB_CHROME_ATLANTA":
      return Lab.CHROME_ATLANTA;
    case 2:
    case "LAB_CHROMEOS_SANTIAM":
      return Lab.CHROMEOS_SANTIAM;
    case 3:
    case "LAB_CHROMEOS_DESTINY":
      return Lab.CHROMEOS_DESTINY;
    case 4:
    case "LAB_CHROMEOS_PROMETHEUS":
      return Lab.CHROMEOS_PROMETHEUS;
    case 5:
    case "LAB_CHROMEOS_ATLANTIS":
      return Lab.CHROMEOS_ATLANTIS;
    case 6:
    case "LAB_CHROMEOS_LINDAVISTA":
      return Lab.CHROMEOS_LINDAVISTA;
    case 7:
    case "LAB_DATACENTER_ATL97":
      return Lab.DATACENTER_ATL97;
    case 8:
    case "LAB_DATACENTER_IAD97":
      return Lab.DATACENTER_IAD97;
    case 9:
    case "LAB_DATACENTER_MTV96":
      return Lab.DATACENTER_MTV96;
    case 10:
    case "LAB_DATACENTER_MTV97":
      return Lab.DATACENTER_MTV97;
    case 11:
    case "LAB_DATACENTER_FUCHSIA":
      return Lab.DATACENTER_FUCHSIA;
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum Lab");
  }
}

export function labToJSON(object: Lab): string {
  switch (object) {
    case Lab.UNSPECIFIED:
      return "LAB_UNSPECIFIED";
    case Lab.CHROME_ATLANTA:
      return "LAB_CHROME_ATLANTA";
    case Lab.CHROMEOS_SANTIAM:
      return "LAB_CHROMEOS_SANTIAM";
    case Lab.CHROMEOS_DESTINY:
      return "LAB_CHROMEOS_DESTINY";
    case Lab.CHROMEOS_PROMETHEUS:
      return "LAB_CHROMEOS_PROMETHEUS";
    case Lab.CHROMEOS_ATLANTIS:
      return "LAB_CHROMEOS_ATLANTIS";
    case Lab.CHROMEOS_LINDAVISTA:
      return "LAB_CHROMEOS_LINDAVISTA";
    case Lab.DATACENTER_ATL97:
      return "LAB_DATACENTER_ATL97";
    case Lab.DATACENTER_IAD97:
      return "LAB_DATACENTER_IAD97";
    case Lab.DATACENTER_MTV96:
      return "LAB_DATACENTER_MTV96";
    case Lab.DATACENTER_MTV97:
      return "LAB_DATACENTER_MTV97";
    case Lab.DATACENTER_FUCHSIA:
      return "LAB_DATACENTER_FUCHSIA";
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum Lab");
  }
}

/**
 * Zone refers to the different network zones under chrome org
 * Next tag: 34
 */
export enum Zone {
  UNSPECIFIED = 0,
  /** ATLANTA - "atl" Building ? Room ? */
  ATLANTA = 1,
  /** CHROMEOS1 - "chromeos1" // US-MTV-1600 // Santiam */
  CHROMEOS1 = 2,
  /**
   * CHROMEOS2 - DEPRECATED "chromeos2" // US-MTV-2081 // Atlantis
   *
   * @deprecated
   */
  CHROMEOS2 = 3,
  /** CHROMEOS3 - "chromeos3" // US-MTV-946 // Lindavista */
  CHROMEOS3 = 4,
  /**
   * CHROMEOS4 - DEPRECATED "chromeos4" // US-MTV-2081 // Destiny
   *
   * @deprecated
   */
  CHROMEOS4 = 5,
  /** CHROMEOS5 - "chromeos5" // US-MTV-946 // Lindavista */
  CHROMEOS5 = 6,
  /** CHROMEOS6 - "chromeos6" // US-MTV-2081 // Prometheus */
  CHROMEOS6 = 7,
  /** CHROMEOS7 - "chromeos7" // US-MTV-946 // Lindavista */
  CHROMEOS7 = 8,
  /** CHROMEOS15 - "chromeos15" // US-MTV-946 // Lindavista */
  CHROMEOS15 = 10,
  /** ATL97 - "atl97" //  US-ATL-MET1 // Room ? */
  ATL97 = 11,
  /** IAD97 - "iad97" // Building ? Room ? */
  IAD97 = 12,
  /** MTV96 - "mtv96" // US-MTV-41 // 1-1M0 */
  MTV96 = 13,
  /** MTV97 - "mtv97" // US-MTV-1950 // 1-144 */
  MTV97 = 14,
  /** FUCHSIA - "lab01" // Building ? Room ? */
  FUCHSIA = 15,
  /** CROS_GOOGLER_DESK - "desk" // For cros assets given to googlers */
  CROS_GOOGLER_DESK = 16,
  /** MTV1950_TESTING - "mtv1950" // temporary zone for testing cros assets in gTransit */
  MTV1950_TESTING = 17,
  /** SATLAB - "satlab" // zone for satlab duts */
  SATLAB = 18,
  /** BROWSER_GOOGLER_DESK - "desk" // for browser assets given to googlers */
  BROWSER_GOOGLER_DESK = 19,
  /** JETSTREAM_B946 - US-MTV-946-1-1E1 */
  JETSTREAM_B946 = 20,
  /** SFO36_NETWORK - "sfo36_network" // US-PAO-EM25 // Room 115 */
  SFO36_NETWORK = 22,
  /** SFO36_BROWSER - "sfo36_browser" // US-PAO-EM25 // Room 105 */
  SFO36_BROWSER = 23,
  /** SFO36_OS - "sfo36_os" // US-PAO-EM25 // Room 114, 116, 117 */
  SFO36_OS = 24,
  /** SFO36_OS_CHROMIUM - "sfo36_os_chromium" // US-PAO-EM25 // CRE199-204 */
  SFO36_OS_CHROMIUM = 21,
  /** SFP_SFPTEST - "sfp_sfptest" // Zone for SfP assets for partner `sfptest` */
  SFP_SFPTEST = 25,
  /** IAD65_OS - "iad65_os" // Zone for datacenter site IAD65 */
  IAD65_OS = 26,
  /** SFP_CROSTEST - "sfp_crostest" // Zone for SfP assets for partner `crostest` */
  SFP_CROSTEST = 27,
  /** SFP_2 - "sfp_2" // Zone for SfP assets for partner // Testhaus ID:2 */
  SFP_2 = 28,
  /** SFP_6 - "sfp_6" // Zone for SfP assets for partner // Testhaus ID:6 */
  SFP_6 = 29,
  /** SFP_4 - "sfp_4" // Zone for SfP assets for partner // Testhaus ID:4; */
  SFP_4 = 30,
  /** SFP_9 - "sfp_9" // Zone for SfP assets for partner // Testhaus ID:9; */
  SFP_9 = 31,
  /** SFP_10 - "sfp_10" // Zone for SfP assets for partner // Testhaus ID:10; */
  SFP_10 = 32,
  /** SFP_13 - "sfp_13" // Zone for SfP assets for partner // Testhaus ID:13; */
  SFP_13 = 33,
}

export function zoneFromJSON(object: any): Zone {
  switch (object) {
    case 0:
    case "ZONE_UNSPECIFIED":
      return Zone.UNSPECIFIED;
    case 1:
    case "ZONE_ATLANTA":
      return Zone.ATLANTA;
    case 2:
    case "ZONE_CHROMEOS1":
      return Zone.CHROMEOS1;
    case 3:
    case "ZONE_CHROMEOS2":
      return Zone.CHROMEOS2;
    case 4:
    case "ZONE_CHROMEOS3":
      return Zone.CHROMEOS3;
    case 5:
    case "ZONE_CHROMEOS4":
      return Zone.CHROMEOS4;
    case 6:
    case "ZONE_CHROMEOS5":
      return Zone.CHROMEOS5;
    case 7:
    case "ZONE_CHROMEOS6":
      return Zone.CHROMEOS6;
    case 8:
    case "ZONE_CHROMEOS7":
      return Zone.CHROMEOS7;
    case 10:
    case "ZONE_CHROMEOS15":
      return Zone.CHROMEOS15;
    case 11:
    case "ZONE_ATL97":
      return Zone.ATL97;
    case 12:
    case "ZONE_IAD97":
      return Zone.IAD97;
    case 13:
    case "ZONE_MTV96":
      return Zone.MTV96;
    case 14:
    case "ZONE_MTV97":
      return Zone.MTV97;
    case 15:
    case "ZONE_FUCHSIA":
      return Zone.FUCHSIA;
    case 16:
    case "ZONE_CROS_GOOGLER_DESK":
      return Zone.CROS_GOOGLER_DESK;
    case 17:
    case "ZONE_MTV1950_TESTING":
      return Zone.MTV1950_TESTING;
    case 18:
    case "ZONE_SATLAB":
      return Zone.SATLAB;
    case 19:
    case "ZONE_BROWSER_GOOGLER_DESK":
      return Zone.BROWSER_GOOGLER_DESK;
    case 20:
    case "ZONE_JETSTREAM_B946":
      return Zone.JETSTREAM_B946;
    case 22:
    case "ZONE_SFO36_NETWORK":
      return Zone.SFO36_NETWORK;
    case 23:
    case "ZONE_SFO36_BROWSER":
      return Zone.SFO36_BROWSER;
    case 24:
    case "ZONE_SFO36_OS":
      return Zone.SFO36_OS;
    case 21:
    case "ZONE_SFO36_OS_CHROMIUM":
      return Zone.SFO36_OS_CHROMIUM;
    case 25:
    case "ZONE_SFP_SFPTEST":
      return Zone.SFP_SFPTEST;
    case 26:
    case "ZONE_IAD65_OS":
      return Zone.IAD65_OS;
    case 27:
    case "ZONE_SFP_CROSTEST":
      return Zone.SFP_CROSTEST;
    case 28:
    case "ZONE_SFP_2":
      return Zone.SFP_2;
    case 29:
    case "ZONE_SFP_6":
      return Zone.SFP_6;
    case 30:
    case "ZONE_SFP_4":
      return Zone.SFP_4;
    case 31:
    case "ZONE_SFP_9":
      return Zone.SFP_9;
    case 32:
    case "ZONE_SFP_10":
      return Zone.SFP_10;
    case 33:
    case "ZONE_SFP_13":
      return Zone.SFP_13;
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum Zone");
  }
}

export function zoneToJSON(object: Zone): string {
  switch (object) {
    case Zone.UNSPECIFIED:
      return "ZONE_UNSPECIFIED";
    case Zone.ATLANTA:
      return "ZONE_ATLANTA";
    case Zone.CHROMEOS1:
      return "ZONE_CHROMEOS1";
    case Zone.CHROMEOS2:
      return "ZONE_CHROMEOS2";
    case Zone.CHROMEOS3:
      return "ZONE_CHROMEOS3";
    case Zone.CHROMEOS4:
      return "ZONE_CHROMEOS4";
    case Zone.CHROMEOS5:
      return "ZONE_CHROMEOS5";
    case Zone.CHROMEOS6:
      return "ZONE_CHROMEOS6";
    case Zone.CHROMEOS7:
      return "ZONE_CHROMEOS7";
    case Zone.CHROMEOS15:
      return "ZONE_CHROMEOS15";
    case Zone.ATL97:
      return "ZONE_ATL97";
    case Zone.IAD97:
      return "ZONE_IAD97";
    case Zone.MTV96:
      return "ZONE_MTV96";
    case Zone.MTV97:
      return "ZONE_MTV97";
    case Zone.FUCHSIA:
      return "ZONE_FUCHSIA";
    case Zone.CROS_GOOGLER_DESK:
      return "ZONE_CROS_GOOGLER_DESK";
    case Zone.MTV1950_TESTING:
      return "ZONE_MTV1950_TESTING";
    case Zone.SATLAB:
      return "ZONE_SATLAB";
    case Zone.BROWSER_GOOGLER_DESK:
      return "ZONE_BROWSER_GOOGLER_DESK";
    case Zone.JETSTREAM_B946:
      return "ZONE_JETSTREAM_B946";
    case Zone.SFO36_NETWORK:
      return "ZONE_SFO36_NETWORK";
    case Zone.SFO36_BROWSER:
      return "ZONE_SFO36_BROWSER";
    case Zone.SFO36_OS:
      return "ZONE_SFO36_OS";
    case Zone.SFO36_OS_CHROMIUM:
      return "ZONE_SFO36_OS_CHROMIUM";
    case Zone.SFP_SFPTEST:
      return "ZONE_SFP_SFPTEST";
    case Zone.IAD65_OS:
      return "ZONE_IAD65_OS";
    case Zone.SFP_CROSTEST:
      return "ZONE_SFP_CROSTEST";
    case Zone.SFP_2:
      return "ZONE_SFP_2";
    case Zone.SFP_6:
      return "ZONE_SFP_6";
    case Zone.SFP_4:
      return "ZONE_SFP_4";
    case Zone.SFP_9:
      return "ZONE_SFP_9";
    case Zone.SFP_10:
      return "ZONE_SFP_10";
    case Zone.SFP_13:
      return "ZONE_SFP_13";
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum Zone");
  }
}

/**
 * Location of the asset(Rack/Machine) in the lab
 * For Browser machine, lab and rack are the only field to fill in.
 * The fine-grained location is mainly for OS machine as we care about rack,
 * row, shelf.
 */
export interface Location {
  /**
   * Each lab has many aisles.
   * This field refers to the aisle number/name in the lab.
   */
  readonly aisle: string;
  /**
   * Each aisle has many rows.
   * This field refers to the row number/name in the aisle.
   */
  readonly row: string;
  /**
   * Each row has many racks.
   * This field refers to the rack number/name in the row.
   */
  readonly rack: string;
  /** The position of the rack in the row. */
  readonly rackNumber: string;
  /**
   * Each rack has many shelves.
   * This field refers to the shelf number/name in the rack.
   */
  readonly shelf: string;
  /**
   * Each shelf has many positions where assets can be placed.
   * This field refers to the position number/name in the shelf
   */
  readonly position: string;
  /**
   * A string descriptor representing location. This can be to
   * store barcode values for location or user defined names.
   */
  readonly barcodeName: string;
  /** Different zones in the chrome org. Required. */
  readonly zone: Zone;
  /**
   * CabinetAssetID of the rack/cabinet the asset is mounted in.
   * This is used as a unique identifier in Nlyte for cabinets.
   */
  readonly rackId: number;
  /** LocationGroupID of the current lab in Nlyte. */
  readonly labId: number;
  /**
   * Format: “Room_Name (City,Building,Floor)”. Lab is interchangeable with
   * Room.
   */
  readonly fullLocationName: string;
}

function createBaseLocation(): Location {
  return {
    aisle: "",
    row: "",
    rack: "",
    rackNumber: "",
    shelf: "",
    position: "",
    barcodeName: "",
    zone: 0,
    rackId: 0,
    labId: 0,
    fullLocationName: "",
  };
}

export const Location = {
  encode(message: Location, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.aisle !== "") {
      writer.uint32(18).string(message.aisle);
    }
    if (message.row !== "") {
      writer.uint32(26).string(message.row);
    }
    if (message.rack !== "") {
      writer.uint32(34).string(message.rack);
    }
    if (message.rackNumber !== "") {
      writer.uint32(42).string(message.rackNumber);
    }
    if (message.shelf !== "") {
      writer.uint32(50).string(message.shelf);
    }
    if (message.position !== "") {
      writer.uint32(58).string(message.position);
    }
    if (message.barcodeName !== "") {
      writer.uint32(66).string(message.barcodeName);
    }
    if (message.zone !== 0) {
      writer.uint32(72).int32(message.zone);
    }
    if (message.rackId !== 0) {
      writer.uint32(80).int32(message.rackId);
    }
    if (message.labId !== 0) {
      writer.uint32(88).int32(message.labId);
    }
    if (message.fullLocationName !== "") {
      writer.uint32(98).string(message.fullLocationName);
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): Location {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseLocation() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 2:
          if (tag !== 18) {
            break;
          }

          message.aisle = reader.string();
          continue;
        case 3:
          if (tag !== 26) {
            break;
          }

          message.row = reader.string();
          continue;
        case 4:
          if (tag !== 34) {
            break;
          }

          message.rack = reader.string();
          continue;
        case 5:
          if (tag !== 42) {
            break;
          }

          message.rackNumber = reader.string();
          continue;
        case 6:
          if (tag !== 50) {
            break;
          }

          message.shelf = reader.string();
          continue;
        case 7:
          if (tag !== 58) {
            break;
          }

          message.position = reader.string();
          continue;
        case 8:
          if (tag !== 66) {
            break;
          }

          message.barcodeName = reader.string();
          continue;
        case 9:
          if (tag !== 72) {
            break;
          }

          message.zone = reader.int32() as any;
          continue;
        case 10:
          if (tag !== 80) {
            break;
          }

          message.rackId = reader.int32();
          continue;
        case 11:
          if (tag !== 88) {
            break;
          }

          message.labId = reader.int32();
          continue;
        case 12:
          if (tag !== 98) {
            break;
          }

          message.fullLocationName = reader.string();
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): Location {
    return {
      aisle: isSet(object.aisle) ? globalThis.String(object.aisle) : "",
      row: isSet(object.row) ? globalThis.String(object.row) : "",
      rack: isSet(object.rack) ? globalThis.String(object.rack) : "",
      rackNumber: isSet(object.rackNumber) ? globalThis.String(object.rackNumber) : "",
      shelf: isSet(object.shelf) ? globalThis.String(object.shelf) : "",
      position: isSet(object.position) ? globalThis.String(object.position) : "",
      barcodeName: isSet(object.barcodeName) ? globalThis.String(object.barcodeName) : "",
      zone: isSet(object.zone) ? zoneFromJSON(object.zone) : 0,
      rackId: isSet(object.rackId) ? globalThis.Number(object.rackId) : 0,
      labId: isSet(object.labId) ? globalThis.Number(object.labId) : 0,
      fullLocationName: isSet(object.fullLocationName) ? globalThis.String(object.fullLocationName) : "",
    };
  },

  toJSON(message: Location): unknown {
    const obj: any = {};
    if (message.aisle !== "") {
      obj.aisle = message.aisle;
    }
    if (message.row !== "") {
      obj.row = message.row;
    }
    if (message.rack !== "") {
      obj.rack = message.rack;
    }
    if (message.rackNumber !== "") {
      obj.rackNumber = message.rackNumber;
    }
    if (message.shelf !== "") {
      obj.shelf = message.shelf;
    }
    if (message.position !== "") {
      obj.position = message.position;
    }
    if (message.barcodeName !== "") {
      obj.barcodeName = message.barcodeName;
    }
    if (message.zone !== 0) {
      obj.zone = zoneToJSON(message.zone);
    }
    if (message.rackId !== 0) {
      obj.rackId = Math.round(message.rackId);
    }
    if (message.labId !== 0) {
      obj.labId = Math.round(message.labId);
    }
    if (message.fullLocationName !== "") {
      obj.fullLocationName = message.fullLocationName;
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<Location>, I>>(base?: I): Location {
    return Location.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<Location>, I>>(object: I): Location {
    const message = createBaseLocation() as any;
    message.aisle = object.aisle ?? "";
    message.row = object.row ?? "";
    message.rack = object.rack ?? "";
    message.rackNumber = object.rackNumber ?? "";
    message.shelf = object.shelf ?? "";
    message.position = object.position ?? "";
    message.barcodeName = object.barcodeName ?? "";
    message.zone = object.zone ?? 0;
    message.rackId = object.rackId ?? 0;
    message.labId = object.labId ?? 0;
    message.fullLocationName = object.fullLocationName ?? "";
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
