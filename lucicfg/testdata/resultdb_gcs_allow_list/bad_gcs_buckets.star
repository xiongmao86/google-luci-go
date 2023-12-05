luci.project(
    name = "proj",
)

luci.resultdb_gcs_allow_list(
    users = "a@example.com",
    gcs_buckets = [1, 2],
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/resultdb_gcs_allow_list/bad_gcs_buckets.star: in <toplevel>
#   ...
# Error: bad "gcs_buckets": got list element of type int, want string
