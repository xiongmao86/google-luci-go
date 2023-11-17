load("@rules_proto//proto:defs.bzl", "proto_library")
load("@io_bazel_rules_go//proto:def.bzl", "go_proto_library")

load("@io_bazel_rules_go//go:def.bzl", "go_library")

proto_library(
    name = "options_proto",
    srcs = ["options.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "@com_google_protobuf//:descriptor_proto",
    ],
)

go_proto_library(
    name = "common_proto_go_proto",
    importpath = "go.chromium.org/luci/common/proto",
    protos = [
        ":options_proto",
    ],
    visibility = ["//visibility:public"],
)