luci.project(
    name = "test",
    buildbucket = "cr-buildbucket.appspot.com",
)
luci.bucket(
    name = "ci",
)

luci.task_backend(
    name = "deafult-backend",
    target = "swarming://chromium-swarm-default",
    config = {"key": "value"},
)

luci.builder.defaults.backend.set("deafult-backend")

luci.custom_metric(
    name = "/chrome/infra/custom/builds/max_age/",
    base = "builder_max_age_scheduled",
    predicates = ["build.tags.get_value(\"os\")!=\"\""],
    # no custom metric fields
)

luci.custom_metric(
    name = "/chrome/infra/custom/builds/started/",
    base = "build_started",
    predicates = ["build.tags.get_value(\"os\")!=\"\""],
    fields = {
        "os": "build.tags.get_value(\"os\")",
    },
)

luci.custom_metric(
    name = "/chrome/infra/custom/builds/completed/",
    base = "build_completed",
    predicates = ["build.status.to_string()==\"INFRA_FAILURE\""],
    fields = {
        # Override a base field
        "status": "\"INFRA_FAILURE\"",
    },
)

luci.builder(
    name = "builder1",
    bucket = "ci",
    executable = luci.recipe(
        name = "recipe",
        cipd_package = "cipd/package",
        cipd_version = "refs/version",
    ),
    custom_metrics = [
        "/chrome/infra/custom/builds/max_age/",
        "/chrome/infra/custom/builds/started/",
        "/chrome/infra/custom/builds/completed/",
    ],
)

# Expect configs:
#
# === cr-buildbucket.cfg
# buckets {
#   name: "ci"
#   swarming {
#     builders {
#       name: "builder1"
#       backend {
#         target: "swarming://chromium-swarm-default"
#         config_json:
#           '{'
#           '  "key": "value"'
#           '}'
#       }
#       recipe {
#         name: "recipe"
#         cipd_package: "cipd/package"
#         cipd_version: "refs/version"
#       }
#       custom_build_metrics {
#         name: "/chrome/infra/custom/builds/max_age/"
#         predicates: "build.tags.get_value(\"os\")!=\"\""
#         base: CUSTOM_BUILD_METRIC_BASE_MAX_AGE_SCHEDULED
#       }
#       custom_build_metrics {
#         name: "/chrome/infra/custom/builds/started/"
#         predicates: "build.tags.get_value(\"os\")!=\"\""
#         fields {
#           key: "experiments"
#           value: "build.experiments.to_string()"
#         }
#         fields {
#           key: "os"
#           value: "build.tags.get_value(\"os\")"
#         }
#         base: CUSTOM_BUILD_METRIC_BASE_STARTED
#       }
#       custom_build_metrics {
#         name: "/chrome/infra/custom/builds/completed/"
#         predicates: "build.status.to_string()==\"INFRA_FAILURE\""
#         fields {
#           key: "experiments"
#           value: "build.experiments.to_string()"
#         }
#         fields {
#           key: "status"
#           value: "\"INFRA_FAILURE\""
#         }
#         base: CUSTOM_BUILD_METRIC_BASE_COMPLETED
#       }
#     }
#   }
# }
# ===
#
# === project.cfg
# name: "test"
# ===
#
# === realms.cfg
# realms {
#   name: "@root"
# }
# realms {
#   name: "ci"
# }
# ===
