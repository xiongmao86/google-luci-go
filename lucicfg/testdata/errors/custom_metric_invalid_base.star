luci.project(
    name = "test",
    buildbucket = "cr-buildbucket.appspot.com",
)
luci.bucket(
    name = "ci",
)

luci.custom_metric(
    name = "/chrome/infra/custom/builds/started/",
    base = "invalid",
    predicates = ["build.tags.get_value(\"key\")!=\"\""],
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/errors/custom_metric_invalid_base.star: in <toplevel>
#   ...
# Error: invalid custom metric base invalid
