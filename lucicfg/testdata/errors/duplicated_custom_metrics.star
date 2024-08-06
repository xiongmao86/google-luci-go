luci.project(
    name = "test",
    buildbucket = "cr-buildbucket.appspot.com",
)
luci.bucket(
    name = "ci",
)

luci.custom_metric(
    name = "/chrome/infra/custom/builds/started/",
    predicates = ["build.tags.get_value(\"key\")!=\"\""],
)

luci.custom_metric(
    name = "/chrome/infra/custom/builds/started/",
    predicates = ["build.tags.get_value(\"key\")!=\"\""],
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/errors/duplicated_custom_metrics.star: in <toplevel>
#   ...
# Error in add_node: luci.custom_metric("/chrome/infra/custom/builds/started/") is redeclared, previous declaration:
#   ...
