/* eslint-disable */
import _m0 from "protobufjs/minimal";
import { Build } from "./build.pb";

export const protobufPackage = "buildbucket.v2";

/** A collection of build-related secrets we might pass from Buildbucket to Kitchen. */
export interface BuildSecrets {
  /** A BUILD token to identify UpdateBuild RPCs associated with the same build. */
  readonly buildToken: string;
  /** Token to allow updating this build's invocation in ResultDB. */
  readonly resultdbInvocationUpdateToken: string;
  /**
   * A START_BUILD token to identify StartBuild RPCs associated with
   * the same build.
   */
  readonly startBuildToken: string;
}

/**
 * Arguments for bbagent command.
 *
 * All paths are relateive to bbagent's working directory, and must be delimited
 * with slashes ("/"), regardless of the host OS.
 */
export interface BBAgentArgs {
  /**
   * Path to the user executable.
   *
   * Deprecated. Superseded by payload_path and `build.exe.cmd`.
   */
  readonly executablePath: string;
  /**
   * Path to the base of the user executable package.
   *
   * Required.
   */
  readonly payloadPath: string;
  /**
   * Path to a directory where each subdirectory is a cache dir.
   *
   * Required.
   */
  readonly cacheDir: string;
  /**
   * List of Gerrit hosts to force git authentication for.
   *
   * By default public hosts are accessed anonymously, and the anonymous access
   * has very low quota. Context needs to know all such hostnames in advance to
   * be able to force authenticated access to them.
   */
  readonly knownPublicGerritHosts: readonly string[];
  /**
   * Initial state of the build, including immutable state such as id and input
   * properties.
   */
  readonly build: Build | undefined;
}

export interface BuildbucketAgentContext {
  /**
   * Should match the task_id that was sent to buildbucket in
   * either RunTaskResposne.Task.Id.Id or in
   * StartBuildTaskRequest.Task.Id.Id
   */
  readonly taskId: string;
  /**
   * The secrets that was provided to the backend from
   * RunTaskRequest or StartBuildTaskResponse.
   *
   * During the task backend migration, the BuildToken secret
   * bytes sent to swarming will be populated here. Bbagent will
   * read LUCI_CONTEXT provided by raw swarming tasks and convert it to
   * BuildbucketAgentContext. All swarming tasks ran as task backend tasks
   * will use BuildbucketAgentContext directly.
   */
  readonly secrets: BuildSecrets | undefined;
}

function createBaseBuildSecrets(): BuildSecrets {
  return { buildToken: "", resultdbInvocationUpdateToken: "", startBuildToken: "" };
}

export const BuildSecrets = {
  encode(message: BuildSecrets, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.buildToken !== "") {
      writer.uint32(10).string(message.buildToken);
    }
    if (message.resultdbInvocationUpdateToken !== "") {
      writer.uint32(18).string(message.resultdbInvocationUpdateToken);
    }
    if (message.startBuildToken !== "") {
      writer.uint32(26).string(message.startBuildToken);
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BuildSecrets {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBuildSecrets() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.buildToken = reader.string();
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.resultdbInvocationUpdateToken = reader.string();
          continue;
        case 3:
          if (tag !== 26) {
            break;
          }

          message.startBuildToken = reader.string();
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): BuildSecrets {
    return {
      buildToken: isSet(object.buildToken) ? globalThis.String(object.buildToken) : "",
      resultdbInvocationUpdateToken: isSet(object.resultdbInvocationUpdateToken)
        ? globalThis.String(object.resultdbInvocationUpdateToken)
        : "",
      startBuildToken: isSet(object.startBuildToken) ? globalThis.String(object.startBuildToken) : "",
    };
  },

  toJSON(message: BuildSecrets): unknown {
    const obj: any = {};
    if (message.buildToken !== "") {
      obj.buildToken = message.buildToken;
    }
    if (message.resultdbInvocationUpdateToken !== "") {
      obj.resultdbInvocationUpdateToken = message.resultdbInvocationUpdateToken;
    }
    if (message.startBuildToken !== "") {
      obj.startBuildToken = message.startBuildToken;
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<BuildSecrets>, I>>(base?: I): BuildSecrets {
    return BuildSecrets.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<BuildSecrets>, I>>(object: I): BuildSecrets {
    const message = createBaseBuildSecrets() as any;
    message.buildToken = object.buildToken ?? "";
    message.resultdbInvocationUpdateToken = object.resultdbInvocationUpdateToken ?? "";
    message.startBuildToken = object.startBuildToken ?? "";
    return message;
  },
};

function createBaseBBAgentArgs(): BBAgentArgs {
  return { executablePath: "", payloadPath: "", cacheDir: "", knownPublicGerritHosts: [], build: undefined };
}

export const BBAgentArgs = {
  encode(message: BBAgentArgs, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.executablePath !== "") {
      writer.uint32(10).string(message.executablePath);
    }
    if (message.payloadPath !== "") {
      writer.uint32(42).string(message.payloadPath);
    }
    if (message.cacheDir !== "") {
      writer.uint32(18).string(message.cacheDir);
    }
    for (const v of message.knownPublicGerritHosts) {
      writer.uint32(26).string(v!);
    }
    if (message.build !== undefined) {
      Build.encode(message.build, writer.uint32(34).fork()).ldelim();
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BBAgentArgs {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBBAgentArgs() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.executablePath = reader.string();
          continue;
        case 5:
          if (tag !== 42) {
            break;
          }

          message.payloadPath = reader.string();
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.cacheDir = reader.string();
          continue;
        case 3:
          if (tag !== 26) {
            break;
          }

          message.knownPublicGerritHosts.push(reader.string());
          continue;
        case 4:
          if (tag !== 34) {
            break;
          }

          message.build = Build.decode(reader, reader.uint32());
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): BBAgentArgs {
    return {
      executablePath: isSet(object.executablePath) ? globalThis.String(object.executablePath) : "",
      payloadPath: isSet(object.payloadPath) ? globalThis.String(object.payloadPath) : "",
      cacheDir: isSet(object.cacheDir) ? globalThis.String(object.cacheDir) : "",
      knownPublicGerritHosts: globalThis.Array.isArray(object?.knownPublicGerritHosts)
        ? object.knownPublicGerritHosts.map((e: any) => globalThis.String(e))
        : [],
      build: isSet(object.build) ? Build.fromJSON(object.build) : undefined,
    };
  },

  toJSON(message: BBAgentArgs): unknown {
    const obj: any = {};
    if (message.executablePath !== "") {
      obj.executablePath = message.executablePath;
    }
    if (message.payloadPath !== "") {
      obj.payloadPath = message.payloadPath;
    }
    if (message.cacheDir !== "") {
      obj.cacheDir = message.cacheDir;
    }
    if (message.knownPublicGerritHosts?.length) {
      obj.knownPublicGerritHosts = message.knownPublicGerritHosts;
    }
    if (message.build !== undefined) {
      obj.build = Build.toJSON(message.build);
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<BBAgentArgs>, I>>(base?: I): BBAgentArgs {
    return BBAgentArgs.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<BBAgentArgs>, I>>(object: I): BBAgentArgs {
    const message = createBaseBBAgentArgs() as any;
    message.executablePath = object.executablePath ?? "";
    message.payloadPath = object.payloadPath ?? "";
    message.cacheDir = object.cacheDir ?? "";
    message.knownPublicGerritHosts = object.knownPublicGerritHosts?.map((e) => e) || [];
    message.build = (object.build !== undefined && object.build !== null) ? Build.fromPartial(object.build) : undefined;
    return message;
  },
};

function createBaseBuildbucketAgentContext(): BuildbucketAgentContext {
  return { taskId: "", secrets: undefined };
}

export const BuildbucketAgentContext = {
  encode(message: BuildbucketAgentContext, writer: _m0.Writer = _m0.Writer.create()): _m0.Writer {
    if (message.taskId !== "") {
      writer.uint32(10).string(message.taskId);
    }
    if (message.secrets !== undefined) {
      BuildSecrets.encode(message.secrets, writer.uint32(18).fork()).ldelim();
    }
    return writer;
  },

  decode(input: _m0.Reader | Uint8Array, length?: number): BuildbucketAgentContext {
    const reader = input instanceof _m0.Reader ? input : _m0.Reader.create(input);
    let end = length === undefined ? reader.len : reader.pos + length;
    const message = createBaseBuildbucketAgentContext() as any;
    while (reader.pos < end) {
      const tag = reader.uint32();
      switch (tag >>> 3) {
        case 1:
          if (tag !== 10) {
            break;
          }

          message.taskId = reader.string();
          continue;
        case 2:
          if (tag !== 18) {
            break;
          }

          message.secrets = BuildSecrets.decode(reader, reader.uint32());
          continue;
      }
      if ((tag & 7) === 4 || tag === 0) {
        break;
      }
      reader.skipType(tag & 7);
    }
    return message;
  },

  fromJSON(object: any): BuildbucketAgentContext {
    return {
      taskId: isSet(object.taskId) ? globalThis.String(object.taskId) : "",
      secrets: isSet(object.secrets) ? BuildSecrets.fromJSON(object.secrets) : undefined,
    };
  },

  toJSON(message: BuildbucketAgentContext): unknown {
    const obj: any = {};
    if (message.taskId !== "") {
      obj.taskId = message.taskId;
    }
    if (message.secrets !== undefined) {
      obj.secrets = BuildSecrets.toJSON(message.secrets);
    }
    return obj;
  },

  create<I extends Exact<DeepPartial<BuildbucketAgentContext>, I>>(base?: I): BuildbucketAgentContext {
    return BuildbucketAgentContext.fromPartial(base ?? ({} as any));
  },
  fromPartial<I extends Exact<DeepPartial<BuildbucketAgentContext>, I>>(object: I): BuildbucketAgentContext {
    const message = createBaseBuildbucketAgentContext() as any;
    message.taskId = object.taskId ?? "";
    message.secrets = (object.secrets !== undefined && object.secrets !== null)
      ? BuildSecrets.fromPartial(object.secrets)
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
