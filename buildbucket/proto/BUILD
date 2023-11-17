load("@io_bazel_rules_go//proto:def.bzl", "go_proto_library")
load("@rules_proto//proto:defs.bzl", "proto_library")
proto_library(
    name = "backend_proto",
    srcs = ["backend.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        ":launcher_proto",
        ":task_proto",
        "@com_google_protobuf//:duration_proto",
        "@com_google_protobuf//:struct_proto",
        "@com_google_protobuf//:timestamp_proto",
        "@com_google_googleapis//google/rpc:status_proto"
    ]
)

proto_library(
    name = "build_field_visibility_proto",
    srcs = ["build_field_visibility.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "@com_google_protobuf//:descriptor_proto",
    ],
)

proto_library(
    name = "build_proto",
    srcs = ["build.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "//resultdb/proto/v1:invocation_proto",
        ":build_field_visibility_proto",
        ":builder_common_proto",
        ":common_proto",
        ":field_option_proto",
        ":step_proto",
        ":task_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:duration_proto",
        "@com_google_protobuf//:struct_proto",
        "@com_google_protobuf//:timestamp_proto",
    ],
)

proto_library(
    name = "builder_common_proto",
    srcs = ["builder_common.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        ":field_option_proto",
        ":project_config_proto",
    ],
)

proto_library(
    name = "builder_service_proto",
    srcs = ["builder_service.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":builder_common_proto",
        ":common_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_googleapis//google/rpc:status_proto",
        "@com_google_protobuf//:empty_proto",
    ],
)

proto_library(
    name = "builds_service_proto",
    srcs = ["builds_service.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "//common/proto/structmask:structmask_proto",
        ":build_proto",
        ":builder_common_proto",
        ":common_proto",
        ":notification_proto",
        ":task_proto",
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_googleapis//google/rpc:status_proto",
        "@com_google_protobuf//:duration_proto",
        "@com_google_protobuf//:field_mask_proto",
        "@com_google_protobuf//:struct_proto",
    ],
)

proto_library(
    name = "common_proto",
    srcs = ["common.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:duration_proto",
        "@com_google_protobuf//:timestamp_proto",
    ],
)

proto_library(
    name = "field_option_proto",
    srcs = ["field_option.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "@com_google_googleapis//google/api:field_behavior_proto",
        "@com_google_protobuf//:descriptor_proto",
    ],
)

proto_library(
    name = "launcher_proto",
    srcs = ["launcher.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":build_proto",
    ],
)

proto_library(
    name = "log_proto",
    srcs = ["log.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "//common/bq/pb:options_proto",
    ],
)

proto_library(
    name = "notification_proto",
    srcs = ["notification.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":build_proto",
        ":common_proto",
    ],
)

proto_library(
    name = "project_config_proto",
    srcs = ["project_config.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        "//common/proto:options_proto",
        "//resultdb/proto/v1:invocation_proto",
        ":common_proto",
        "@com_google_protobuf//:duration_proto",
        "@com_google_protobuf//:wrappers_proto",
    ],
)

proto_library(
    name = "service_config_proto",
    srcs = ["service_config.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":project_config_proto",
    ],
)

proto_library(
    name = "step_proto",
    srcs = ["step.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        "@com_google_protobuf//:timestamp_proto",
    ],
)

proto_library(
    name = "task_proto",
    srcs = ["task.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
    deps = [
        ":common_proto",
        ":field_option_proto",
        "@com_google_protobuf//:struct_proto",
    ],
)

proto_library(
    name = "token_proto",
    srcs = ["token.proto"],
    visibility = ["//visibility:public"],
    import_prefix = "go.chromium.org/luci/",
)

go_proto_library(
    name = "buildbucket_go_proto",
    importpath = "go.chromium.org/luci/buildbucket/proto",
    protos = [
        ":backend_proto",
        ":build_field_visibility_proto",
        ":build_proto",
        ":builder_common_proto",
        ":builder_service_proto",
        ":builds_service_proto",
        ":common_proto",
        ":field_option_proto",
        ":launcher_proto",
        ":log_proto",
        ":notification_proto",
        ":project_config_proto",
        ":service_config_proto",
        ":step_proto",
        ":task_proto",
        ":token_proto",
    ],
    visibility = ["//visibility:public"],
    deps = [
        "//resultdb/proto/v1:resultdb_proto_v1_go_proto",
        "@org_golang_google_genproto//googleapis/api/annotations:go_default_library",
        "@org_golang_google_genproto//googleapis/rpc/status:go_default_library",
        "//common/proto:common_proto_go_proto",
        "//common/bq/pb:options_go_proto",
        "//common/proto/structmask:common_proto_structmask_go_proto"
    ]
)