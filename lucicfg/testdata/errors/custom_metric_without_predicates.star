luci.project(
    name = "test",
    buildbucket = "cr-buildbucket.appspot.com",
)
luci.bucket(
    name = "ci",
)

luci.custom_metric(
    name = "/chrome/infra/custom/builds/started/",
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/errors/custom_metric_without_predicates.star: in <toplevel>
#   ...
# Error in _custom_metric: function _custom_metric missing 1 argument (predicates)
