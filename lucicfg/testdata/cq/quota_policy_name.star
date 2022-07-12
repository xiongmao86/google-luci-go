def good_names():
    success = lambda name: luci.cq_quota_policy(name = name)
    success("this_is_a_good_name")
    success("policy-abc@test.com")

def invalid_names():
    def fail(name, msg):
        assert.fails(lambda: luci.cq_quota_policy(name = name), msg)

    fail("", "must not be empty")
    fail("@a", "should match \"\\^\\[")
    fail("Abc Def", "should match \"\\^\\[")

def duplicate_names():
    luci.cq_quota_policy(name = "my_policy")
    assert.fails(
        lambda: luci.cq_quota_policy(name = "my_policy"),
        "luci\\.cq_quota_policy\\(\"my_policy\"\\) is redeclared",
    )

good_names()
invalid_names()
duplicate_names()
