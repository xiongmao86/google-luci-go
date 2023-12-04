# LUCI CIPD SLSA BuildType v1 spec

This document is a loose description of the SLSA v1 BuildType spec for CIPD packages. The spec may well _grow_, but it will not shrink to less than this size.

Upstream values do not change regardless of usage.

This spec is written to aid LUCI developers to properly create their specifications. Tables are differentiated between proto files and JSON structures. The proto files are taken from [the In-ToTo protocol buffer definitions](https://github.com/in-toto/attestation/tree/2eae9974359a44270fce20fd9405c08867a0c1ff). The proto files have schemas that can be checked at compile-time (for statically checked langugages), while the JSON files are embedded text JSON within those protocol buffers that have no schema.

## Statement (Proto)

| Field           | Description            | Example                           |
| --------------- | ---------------------- | --------------------------------- |
| `Type`          | Statement type/version | (From [upstream](https://slsa.dev/spec/v1.0/provenance#schema)) <https://in-toto.io/Statement/v1> |
| `Subject`       | See Resource Descriptor | See Resource Descriptor            |
| `PredicateType` | Predicate type/version | (From [upstream](https://slsa.dev/spec/v1.0/provenance#schema)) <https://slsa.dev/provenance/v1>  |
| `Predicate`     | See Predicate          | See Predicate                     |

## Resource Descriptor (Proto)

| Field    | Description           | Example |
| -------- | --------------------- | ------- |
| `Name`   | The CIPD package name |         |
| `Digest` | The CIPD instance ID  |         |

## Predicate (JSON)

| Field             | Description          | Example              |
| ----------------- | -------------------- | -------------------- |
| `buildDefinition` | See Build Definition | See Build Definition |
| `runDetails`      | See Run Details      | See Run Details      |

## Build definition (JSON)

| Field                                             | Description                                | Example                                                                            |
| ------------------------------------------------- | ------------------------------------------ | ---------------------------------------------------------------------------------- |
| `buildType`                                       | Link to this document                      | (Static) <https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/provenance/slsa/buildConfig/v1/README.md> |
| `externalParameters.buildConfigSource.repository` | Location/version of recipes repository in SPDX format            | `git+https://fuchsia.googlesource.com/infra/recipes@da39a3ee5e6b4b0d3255bfef95601890afd80709`>                 |`                               |
| `externalParameters.buildConfigSource.path`       | Recipes entry point                        | `recipes.py` (relative path from repository root)                                                                      |

## Run details (JSON)

| Field     | Description                                   | Example                                           |
| --------- | --------------------------------------------- | ------------------------------------------------- |
| `builder.id` | Chosen ID registered with BCID | `//bcid.corp.google.com/builders/luci/l2` |
