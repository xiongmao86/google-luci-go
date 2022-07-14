luci.project(name = "foo")
luci.cq_group(
    name = "main cq",
    watch = [cq.refset("https://example.googlesource.com/proj/repo")],
    acls = [acl.entry(acl.CQ_COMMITTER, groups = ["committer"])],
    # to avoid an error for orphan quota_policies.
    user_quotas = [
        "this_is_a_good_name",
        "policy-abc@test.com",
        "my_policy",
    ],
)

# good names
luci.cq_quota_policy(name = "this_is_a_good_name", principals = ["user:foo"])
luci.cq_quota_policy(name = "policy-abc@test.com", principals = ["group:bar"])

# bad names
def fail(name, msg):
    assert.fails(lambda: luci.cq_quota_policy(name = name), msg)

fail("", "must not be empty")
fail("@a", "should match \"\\^\\[")
fail("Abc Def", "should match \"\\^\\[")

# duplicate names
luci.cq_quota_policy(name = "my_policy", principals = ["user:someone"])
assert.fails(
    lambda: luci.cq_quota_policy(name = "my_policy", principals = ["user:else"]),
    "luci\\.cq_quota_policy\\(\"my_policy\"\\) is redeclared",
)
