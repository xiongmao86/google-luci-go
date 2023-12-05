luci.project(
    name = "proj",
)

luci.resultdb_gcs_allow_list(
    users = [123, 234],
    gcs_buckets = "proj-test-logs-a",
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/resultdb_gcs_allow_list/bad_users.star: in <toplevel>
#   ...
# Error: bad "users": got list element of type int, want string
