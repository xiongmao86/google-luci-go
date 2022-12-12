luci.project(
    name = "test",
    buildbucket = "cr-buildbucket.appspot.com",
)
luci.bucket(
    name = "ci"
)

luci.task_backend(
    target = "swarmingchromium-swarm",
    config_json = {"key": "value"},
)
luci.builder(
    name = "builder1",
    bucket = "ci",
    executable = luci.recipe(
        name = "recipe",
        cipd_package = "cipd/package",
        cipd_version = "refs/version",
    ),
    task_backend = "swarmingchromium-swarm",
)


# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/errors/bad_task_backend.star: in <toplevel>
#   ...
# Error: bad %r: invalid format for %s ("target", "swarmingchromium-swarm")