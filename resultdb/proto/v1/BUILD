load("@rules_proto//proto:defs.bzl", "proto_library")
load("@io_bazel_rules_go//proto:def.bzl", "go_proto_library")

proto_library(
    name = "artifact_proto",
    srcs = ["artifact.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:timestamp_proto",
    ],
)

proto_library(
    name = "common_proto",
    srcs = ["common.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "@com_google_protobuf//:timestamp_proto",
    ],
)

proto_library(
    name = "failure_reason_proto",
    srcs = ["failure_reason.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
)

proto_library(
    name = "invocation_proto",
    srcs = ["invocation.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        ":predicate_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:struct_proto",
        "@com_google_protobuf//:timestamp_proto",
    ],
)

proto_library(
    name = "notification_proto",
    srcs = ["notification.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
)

proto_library(
    name = "predicate_proto",
    srcs = ["predicate.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
    ],
)

proto_library(
    name = "recorder_proto",
    srcs = ["recorder.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":artifact_proto",
        ":invocation_proto",
        ":test_result_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:empty_proto",
        "@com_google_protobuf//:field_mask_proto",
    ],
)

proto_library(
    name = "resultdb_proto",
    srcs = ["resultdb.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":artifact_proto",
        ":invocation_proto",
        ":predicate_proto",
        ":test_metadata_proto",
        ":test_result_proto",
        ":test_variant_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:field_mask_proto",
    ],
)

proto_library(
    name = "test_metadata_proto",
    srcs = ["test_metadata.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:struct_proto",
    ],
)

proto_library(
    name = "test_result_proto",
    srcs = ["test_result.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        ":failure_reason_proto",
        ":test_metadata_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:duration_proto",
        "@com_google_protobuf//:struct_proto",
        "@com_google_protobuf//:timestamp_proto",
    ],
)

proto_library(
    name = "test_variant_proto",
    srcs = ["test_variant.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        ":test_metadata_proto",
        ":test_result_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
    ],
)

go_proto_library(
    name = "resultdb_proto_v1_go_proto",
    importpath = "go.chromium.org/luci/resultdb/proto/v1",
    protos = [
        ":artifact_proto",
        ":common_proto",
        ":failure_reason_proto",
        ":invocation_proto",
        ":notification_proto",
        ":predicate_proto",
        ":recorder_proto",
        ":resultdb_proto",
        ":test_metadata_proto",
        ":test_result_proto",
        ":test_variant_proto",
    ],
    visibility = ["//visibility:public"],
    deps = ["@org_golang_google_genproto//googleapis/api/annotations:go_default_library"]
)
