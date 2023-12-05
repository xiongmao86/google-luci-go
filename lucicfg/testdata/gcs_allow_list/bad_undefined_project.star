luci.gcs_allow_list(
    users = "a@example.com",
    buckets = "proj-test-logs-a",
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/gcs_allow_list/bad_undefined_project.star: in <toplevel>
#   <builtin>: in _gcs_allow_list
#   @stdlib//internal/graph.star: in _add_edge
# Error: luci.gcs_allow_list_root("...") refers to undefined luci.project("...")
