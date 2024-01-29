/* eslint-disable */
import _m0 from "protobufjs/minimal";
import { Timestamp } from "../../../../../google/protobuf/timestamp.pb";

export const protobufPackage = "unifiedfleet.api.v1.models";

/** Next tag: 16 */
export enum State {
  UNSPECIFIED = 0,
  /** REGISTERED - Equlavant to the concept in ChromeOS lab: needs_deploy */
  REGISTERED = 1,
  /**
   * DEPLOYED_PRE_SERVING - Deployed but not placed in prod. It's only a temporarily state for browser machine
   * as there's no service to push a deployed machine to prod automatically yet.
   */
  DEPLOYED_PRE_SERVING = 9,
  /** DEPLOYED_TESTING - Deployed to the prod infrastructure, but for testing. */
  DEPLOYED_TESTING = 2,
  /** SERVING - Deployed to the prod infrastructure, serving. */
  SERVING = 3,
  /** NEEDS_RESET - Deployed to the prod infrastructure, but required cleanup and verify the machine. */
  NEEDS_RESET = 10,
  /** NEEDS_REPAIR - Deployed to the prod infrastructure, but needs repair. */
  NEEDS_REPAIR = 5,
  /**
   * REPAIR_FAILED - Deployed to the prod infrastructure, but failed to be repaired in previous step
   * and required new attempt for repairing.
   */
  REPAIR_FAILED = 11,
  /** DISABLED - Deployed to the prod infrastructure, but get disabled. */
  DISABLED = 6,
  /** RESERVED - Deployed to the prod infrastructure, but get reserved (e.g. locked). */
  RESERVED = 7,
  /** DECOMMISSIONED - Decommissioned from the prod infrastructure, but still leave in UFS record. */
  DECOMMISSIONED = 8,
  /** DEPLOYING - Deploying the resource with required configs just before it is READY */
  DEPLOYING = 12,
  /** READY - Resource is ready for use or free to use */
  READY = 13,
  /** BUILD - Resource is in the process of being built out or assembled. */
  BUILD = 14,
  /**
   * MISSING - Resource is not detected and has gone missing. Possibly still physically
   * connected but needs a repair.
   */
  MISSING = 15,
}

export function stateFromJSON(object: any): State {
  switch (object) {
    case 0:
    case "STATE_UNSPECIFIED":
      return State.UNSPECIFIED;
    case 1:
    case "STATE_REGISTERED":
      return State.REGISTERED;
    case 9:
    case "STATE_DEPLOYED_PRE_SERVING":
      return State.DEPLOYED_PRE_SERVING;
    case 2:
    case "STATE_DEPLOYED_TESTING":
      return State.DEPLOYED_TESTING;
    case 3:
    case "STATE_SERVING":
      return State.SERVING;
    case 10:
    case "STATE_NEEDS_RESET":
      return State.NEEDS_RESET;
    case 5:
    case "STATE_NEEDS_REPAIR":
      return State.NEEDS_REPAIR;
    case 11:
    case "STATE_REPAIR_FAILED":
      return State.REPAIR_FAILED;
    case 6:
    case "STATE_DISABLED":
      return State.DISABLED;
    case 7:
    case "STATE_RESERVED":
      return State.RESERVED;
    case 8:
    case "STATE_DECOMMISSIONED":
      return State.DECOMMISSIONED;
    case 12:
    case "STATE_DEPLOYING":
      return State.DEPLOYING;
    case 13:
    case "STATE_READY":
      return State.READY;
    case 14:
    case "STATE_BUILD":
      return State.BUILD;
    case 15:
    case "STATE_MISSING":
      return State.MISSING;
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum State");
  }
}

export function stateToJSON(object: State): string {
  switch (object) {
    case State.UNSPECIFIED:
      return "STATE_UNSPECIFIED";
    case State.REGISTERED:
      return "STATE_REGISTERED";
    case State.DEPLOYED_PRE_SERVING:
      return "STATE_DEPLOYED_PRE_SERVING";
    case State.DEPLOYED_TESTING:
      return "STATE_DEPLOYED_TESTING";
    case State.SERVING:
      return "STATE_SERVING";
    case State.NEEDS_RESET:
      return "STATE_NEEDS_RESET";
    case State.NEEDS_REPAIR:
      return "STATE_NEEDS_REPAIR";
    case State.REPAIR_FAILED:
      return "STATE_REPAIR_FAILED";
    case State.DISABLED:
      return "STATE_DISABLED";
    case State.RESERVED:
      return "STATE_RESERVED";
    case State.DECOMMISSIONED:
      return "STATE_DECOMMISSIONED";
    case State.DEPLOYING:
      return "STATE_DEPLOYING";
    case State.READY:
      return "STATE_READY";
    case State.BUILD:
      return "STATE_BUILD";
    case State.MISSING:
      return "STATE_MISSING";
    default:
      throw new globalThis.Error("Unrecognized enum value " + object + " for enum State");
  }
}

/**
 * There's no exposed API for users to directly retrieve a state record.
 *
 * Ideally, state record can only be modified internally by UFS after some essential
 * preconditions are fulfilled.
 *
 * Users will focus on the tasks triggered by any state change instead of the state
 * itself, e.g. once the state of a machine is changed to registered, lab admins will
 * know it by founding more machines are listed for waiting for further configurations,
 * instead of actively monitoring it by any tooling.
 */
export interface StateRecord {
  /**
   * The string resource_name could be an ID of a rack, machine, RPM and switches.
   * It can also be the ID of virtual concepts, e.g. LSE and vlan.
   * The format of the resource name will be “racks/XXX” or “rpms/XXX” to help to
   * distinguish the type of the resource.
   */
  readonly resourceName: string;
  readonly state: State;
  readonly user: string;
  readonly ticket: string;
  readonly description: string;
  /** Record the last update timestamp of this machine (In UTC timezone) */
  readonly updateTime: string | undefined;
}

function createBaseStateRecord(): StateRecord {
  return { resourceName: "", state: 0, user: "", ticket: "", description: "", updateTime: undefined };
}

export const StateRecord = {
  encode(message: StateRecord, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.resourceName !== "") {
      writer.uint32(10).string(message.resourceName);
    }
    if (message.state !== 0) {
      writer.uint32(16).int32(message.state);
    }
    if (message.user !== "") {
      writer.uint32(26).string(message.user);
    }
    if (message.ticket !== "") {
      writer.uint32(34).string(message.ticket);
    }
    if (message.description !== "") {
      writer.uint32(42).string(message.description);
    }
    if (message.updateTime !== undefined) {
      Timestamp.encode(toTimestamp(message.updateTime), writer.uint32(50).fork()).ldelim();
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): StateRecord {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseStateRecord() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.resourceName = reader.string();
          continue;
        case 2:
          if (tag !== 16) {
            break;
          }

          message.state = reader.int32() as any;
          continue;
        case 3:
          if (tag !== 26) {
            break;
          }

          message.user = reader.string();
          continue;
        case 4:
          if (tag !== 34) {
            break;
          }

          message.ticket = reader.string();
          continue;
        case 5:
          if (tag !== 42) {
            break;
          }

          message.description = reader.string();
          continue;
        case 6:
          if (tag !== 50) {
            break;
          }

          message.updateTime = fromTimestamp(Timestamp.decode(reader, reader.uint32()));
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): StateRecord {
    return {
      resourceName: isSet(object.resourceName) ? globalThis.String(object.resourceName) : "",
      state: isSet(object.state) ? stateFromJSON(object.state) : 0,
      user: isSet(object.user) ? globalThis.String(object.user) : "",
      ticket: isSet(object.ticket) ? globalThis.String(object.ticket) : "",
      description: isSet(object.description) ? globalThis.String(object.description) : "",
      updateTime: isSet(object.updateTime) ? globalThis.String(object.updateTime) : undefined,
    };
  },

  toJSON(message: StateRecord): unknown {
    const obj: any = {};
    if (message.resourceName !== "") {
      obj.resourceName = message.resourceName;
    }
    if (message.state !== 0) {
      obj.state = stateToJSON(message.state);
    }
    if (message.user !== "") {
      obj.user = message.user;
    }
    if (message.ticket !== "") {
      obj.ticket = message.ticket;
    }
    if (message.description !== "") {
      obj.description = message.description;
    }
    if (message.updateTime !== undefined) {
      obj.updateTime = message.updateTime;
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<StateRecord>, I>>(base?: I): StateRecord {
    return StateRecord.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<StateRecord>, I>>(object: I): StateRecord {
    const message = createBaseStateRecord() as any;
    message.resourceName = object.resourceName ?? "";
    message.state = object.state ?? 0;
    message.user = object.user ?? "";
    message.ticket = object.ticket ?? "";
    message.description = object.description ?? "";
    message.updateTime = object.updateTime ?? undefined;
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

function toTimestamp(dateStr: string): Timestamp {
  const date = new globalThis.Date(dateStr);
  const seconds = Math.trunc(date.getTime() / 1_000).toString();
  const nanos = (date.getTime() % 1_000) * 1_000_000;
  return { seconds, nanos };
}

function fromTimestamp(t: Timestamp): string {
  let millis = (globalThis.Number(t.seconds) || 0) * 1_000;
  millis += (t.nanos || 0) / 1_000_000;
  return new globalThis.Date(millis).toISOString();
}

function isSet(value: any): boolean {
  return value !== null && value !== undefined;
}
