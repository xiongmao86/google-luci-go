# good names
cq.quota_policy(name = "this_is_a_good_name", users = ["foo@test.com"])
cq.quota_policy(name = "policy-abc@test.com", groups = ["engineers"])

# bad names
def fail(name, msg):
    assert.fails(lambda: cq.quota_policy(name = name), msg)

fail("", "must not be empty")
fail("@a", "should match \"\\^\\[")
fail("Abc Def", "should match \"\\^\\[")
