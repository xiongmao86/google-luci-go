luci.project(
    name = "test",
    buildbucket = "cr-buildbucket.appspot.com",
    swarming = "chromium-swarm-dev.appspot.com",
)
luci.bucket(
    name = "ci",
)

luci.task_backend(
    name = "my_task_backend",
    target = "swarming://chromium-swarm",
    config = {"key": "value"},
)

luci.task_backend(
    name = "alt_backend",
    target = "swarming://chromium-swarm-alt",
    config = {"key": "value"},
)

luci.builder(
    name = "builder1",
    bucket = "ci",
    executable = luci.recipe(
        name = "recipe",
        cipd_package = "cipd/package",
        cipd_version = "refs/version",
    ),
    backend = "my_task_backend",
    backend_alt = "alt_backend",
)

luci.builder(
    name = "builder2",
    bucket = "ci",
    executable = luci.recipe(
        name = "recipe",
        cipd_package = "cipd/package",
        cipd_version = "refs/version",
    ),
    backend = "my_task_backend",
    backend_alt = "alt_backend",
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
#         target: "swarming://chromium-swarm"
#         config_json:
#           '{'
#           '  "key": "value"'
#           '}'
#       }
#       backend_alt {
#         target: "swarming://chromium-swarm-alt"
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
#     }
#     builders {
#       name: "builder2"
#       backend {
#         target: "swarming://chromium-swarm"
#         config_json:
#           '{'
#           '  "key": "value"'
#           '}'
#       }
#       backend_alt {
#         target: "swarming://chromium-swarm-alt"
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
#     }
#   }
# }
# common_config {
#   backend_targets: "swarming://chromium-swarm"
#   backend_targets: "swarming://chromium-swarm-alt"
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
