# Fuchsia SLSA v1 spec

This document is a loose description of the SLSA v1 spec. The spec may well _grow_, but it will not shrink to less than this size.

Static values do not change regardless of usage.

## Statement (Proto)

| Field           | Description            | Example                           |
| --------------- | ---------------------- | --------------------------------- |
| `Type`          | Statement type/version | (Static) <https://in-toto.io/Statement/v1> |
| `Subject`       | See Resource Descriptor | See Resource Descriptor            |
| `PredicateType` | Predicate type/version | (Static) <https://slsa.dev/provenance/v1>  |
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
| `externalParameters.buildConfigSource.path`       | Recipes entry point                        | `recipes.py`                                                                       |

## Run details (JSON)

| Field     | Description                                   | Example                                           |
| --------- | --------------------------------------------- | ------------------------------------------------- |
| `builder` | Chosen ID registered with BCID | `//bcid.corp.google.com/builders/luci/fuchsia/l1` |
