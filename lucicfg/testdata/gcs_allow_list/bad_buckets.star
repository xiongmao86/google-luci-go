luci.project(
    name = "proj",
)

luci.resultdb()

luci.gcs_allow_list(
    users = "a@example.com",
    buckets = [1, 2],
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/gcs_allow_list/bad_buckets.star: in <toplevel>
#   ...
# Error: bad "buckets": got list element of type int, want string
