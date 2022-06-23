load("@stdlib//internal/luci/lib/cq.star", "cq")

luci.project(
    name = "foo",
)

luci.cq_group(
    name = "main-cq",
    watch = [
        cq.refset("https://example.googlesource.com/proj/repo"),
    ],
    acls = [
        acl.entry(acl.CQ_COMMITTER, groups = ["committer"]),
    ],
)

luci.cq_user_quota_config(
    cq_group = "main-cq",
    policies = [
        cq.quota_policy(user = "foo@test.com"),
    ],
)

luci.cq_user_quota_config(
    cq_group = "main-cq",
)

# Expect errors like:
#
# Traceback (most recent call last):
#   //testdata/cq/dup_user_quota_config.star: in <toplevel>
#   ...
# Error in add_node: luci.cq_user_quota_config("main-cq") is redeclared, previous declaration:
# ...
