luci.resultdb()

luci.gcs_allow_list(
    users = "a@example.com",
    buckets = "proj-test-logs-a",
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/gcs_allow_list/bad_undefined_project.star: in <toplevel>
#   <builtin>: in _resultdb
#   @stdlib//internal/graph.star: in _add_edge
# Error: luci.resultdb("...") refers to undefined luci.project("...")
