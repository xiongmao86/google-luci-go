load("@rules_proto//proto:defs.bzl", "proto_library")
load("@io_bazel_rules_go//proto:def.bzl", "go_proto_library")

load("@io_bazel_rules_go//go:def.bzl", "go_library")

proto_library(
    name = "structmask_proto",
    srcs = ["structmask.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
)

go_proto_library(
    name = "common_proto_structmask_go_proto",
    importpath = "go.chromium.org/luci/common/proto/structmask",
    protos = [
        ":structmask_proto",
    ],
    visibility = ["//visibility:public"],
)