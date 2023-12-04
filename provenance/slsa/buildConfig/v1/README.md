# LUCI CIPD SLSA BuildType v1 spec

This document is a loose description of the SLSA v1 BuildType spec for CIPD packages. The spec may well _grow_, but it will not shrink to less than this size.

Upstream values do not change regardless of usage.

This spec is written to aid LUCI developers to properly create their specifications. While the specification is written as JSON, if you can use the proto files from [the In-ToTo protocol buffer definitions](https://github.com/in-toto/attestation/tree/2eae9974359a44270fce20fd9405c08867a0c1ff). The proto files have schemas that can be checked at compile-time (for statically checked langugages), while the JSON files are embedded text JSON within those protocol buffers that have no schema.

## Statement

| Field           | Description             | Example                                                                                           |
| --------------- | ----------------------- | ------------------------------------------------------------------------------------------------- |
| `_type`         | Statement type/version  | (From [upstream](https://slsa.dev/spec/v1.0/provenance#schema)) <https://in-toto.io/Statement/v1> |
| `subject`       | See Resource Descriptor | See Resource Descriptor                                                                           |
| `predicateType` | Predicate type/version  | (From [upstream](https://slsa.dev/spec/v1.0/provenance#schema)) <https://slsa.dev/provenance/v1>  |
| `predicate`     | See Predicate           | See Predicate                                                                                     |

## Resource Descriptor

| Field    | Description           | Example |
| -------- | --------------------- | ------- |
| `name`   | The CIPD package name |         |
| `digest` | The CIPD instance ID  |         |

## Predicate

| Field             | Description          | Example              |
| ----------------- | -------------------- | -------------------- |
| `buildDefinition` | See Build Definition | See Build Definition |
| `runDetails`      | See Run Details      | See Run Details      |

## Build definition

| Field                                             | Description                                                                                                                                                                        | Example                                                                                                                    |
| ------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `buildType`                                       | Link to this document                                                                                                                                                              | (Static) <https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/provenance/slsa/buildConfig/v1/README.md> |
| `resolvedDependencies`                            | Location/version of recipes repository in SPDX format. This must be the fully-resolved form by the builder. Tags/branches are specified in `externalParameters.buildConfigSource`. | `git+https://fuchsia.googlesource.com/infra/recipes@da39a3ee5e6b4b0d3255bfef95601890afd80709`                              |
| `externalParameters.buildConfigSource.repository` | Location/version of recipes repository in SPDX format. This can be a commit SHA, tag or branch.                                                                                    | `git+https://fuchsia.googlesource.com/infra/recipes@ref/heads/main`                                                        |
| `externalParameters.buildConfigSource.path`       | Recipes entry point                                                                                                                                                                | `recipes.py` (relative path from repository root)                                                                          |
| `externalParameters.luci.recipe.name`             | [See LUCI recipe definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.recipe-args)                                                                                                                                                                                    |                                                                                                                            |
| `externalParameters.luci.recipe.cipd_package`     |  [See LUCI recipe definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.recipe-args)                                                                                                                                                                                  |                                                                                                                            |
| `externalParameters.luci.recipe.cipd_version`     |    [See LUCI recipe definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.recipe-args)                                                                                                                                                                                |                                                                                                                            |
| `externalParameters.luci.recipe.use_bbagent`      |    [See LUCI recipe definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.recipe-args)                                                                                                                                                                                |                                                                                                                            |
| `externalParameters.luci.recipe.use_python3`      |    [See LUCI recipe definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.recipe-args)                                                                                                                                                                                |                                                                                                                            |
| `externalParameters.luci.recipe.wrapper`      |        [See LUCI recipe definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.recipe-args)                                                                                                                                                                            |                                                                                                                            |
| `externalParameters.luci.builder.name`      |        [See LUCI builder definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.builder)                                                                                                                                                                            |                                                                                                                            |
| `externalParameters.luci.builder.bucket`      |        [See LUCI builder definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.builder)                                                                                                                                                                            |                                                                                                                            |
| `externalParameters.luci.builder.executable`      |        [See LUCI builder definition](https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/lucicfg/doc/README.md#luci.builder)                                                                                                                                                                            |                                                                                                                            |

## Run details

| Field        | Description                    | Example                                   |
| ------------ | ------------------------------ | ----------------------------------------- |
| `builder.id` | Chosen ID registered with BCID | `//bcid.corp.google.com/builders/luci/l2` |
