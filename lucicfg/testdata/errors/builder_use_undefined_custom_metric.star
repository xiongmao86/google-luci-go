luci.project(
    name = "test",
    buildbucket = "cr-buildbucket.appspot.com",
)
luci.bucket(
    name = "ci",
)

luci.custom_metric(
    name = "/chrome/infra/custom/builds/started/",
    base = "build_started",
    predicates = ["build.tags.get_value(\"key\")!=\"\""],
)

luci.builder(
    name = "builder1",
    bucket = "ci",
    executable = luci.recipe(
        name = "recipe",
        cipd_package = "cipd/package",
        cipd_version = "refs/version",
    ),
    custom_metrics = ["unregistered_metric"],
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/errors/builder_use_undefined_custom_metric.star: in <toplevel>
#   ...
# Error: luci.builder("ci/builder1") refers to undefined luci.custom_metric("unregistered_metric")
