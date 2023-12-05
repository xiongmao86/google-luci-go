luci.project(
    name = "proj",
)

luci.resultdb()

luci.gcs_allow_list(
    users = [123, 234],
    buckets = "proj-test-logs-a",
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/gcs_allow_list/bad_users.star: in <toplevel>
#   ...
# Error: bad "users": got list element of type int, want string
