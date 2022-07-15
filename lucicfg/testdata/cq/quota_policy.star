# good names
luci.cq_quota_policy(name = "this_is_a_good_name", users = ["foo@test.com"])
luci.cq_quota_policy(name = "policy-abc@test.com", groups = ["engineers"])

# bad names
def fail(name, msg):
    assert.fails(lambda: luci.cq_quota_policy(name = name), msg)

fail("", "must not be empty")
fail("@a", "should match \"\\^\\[")
fail("Abc Def", "should match \"\\^\\[")

# duplicate names
luci.cq_quota_policy(name = "my_policy")
assert.fails(
    lambda: luci.cq_quota_policy(name = "my_policy"),
    "luci\\.cq_quota_policy\\(\"my_policy\"\\) is redeclared",
)
