luci.resultdb_gcs_allow_list(
    users = "a@example.com",
    gcs_buckets = "proj-test-logs-a",
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/resultdb_gcs_allow_list/bad_undefined_project.star: in <toplevel>
#   <builtin>: in _resultdb_gcs_allow_list
#   @stdlib//internal/graph.star: in _add_edge
# Error: luci.resultdb_gcs_allow_list_root("...") refers to undefined luci.project("...")
