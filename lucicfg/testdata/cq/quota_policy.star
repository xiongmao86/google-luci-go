load("@stdlib//internal/luci/lib/cq.star", "cq")

assert.fails(
    lambda: cq.quota_policy(),
    "missing param: either user or cria_group must be set",
)
assert.fails(
    lambda: cq.quota_policy(user = "foo", cria_group = "bar"),
    'only either user or cria_group can be set, not both: "foo" "bar"',
)
