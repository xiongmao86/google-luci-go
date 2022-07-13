luci.project(name = "foo")

luci.cq_quota_policy(name = "policy1", principals = ["user:someone"])
luci.cq_quota_policy(name = "policy2", principals = ["group:abc"])
luci.cq_quota_policy(name = "policy3")

def cq_group(name, user_quotas, user_quotas_default):
    luci.cq_group(
        name = name,
        watch = [cq.refset("https://example.googlesource.com/proj/repo")],
        acls = [acl.entry(acl.CQ_COMMITTER, groups = ["committer"])],
        user_quotas = user_quotas,
        user_quota_default = user_quotas_default,
    )

# cq_quota_policy(s) can be used in multiple cq_group(s), as long as
# they are used only once in each group.
cq_group("cq 1", ["policy1", "policy2"], "policy3")
cq_group("cq 2", ["policy1", "policy2"], None)

assert.fails(
    lambda: cq_group("cq 3", ["policy1", "policy1"], None),
    "user_quotas: duplicate policy 'policy1'",
)
assert.fails(
    lambda: cq_group("cq 3", ["policy1", "policy2"], "policy2"),
    "user_quota_default: 'policy2' already used in user_quotas",
)

# user_quotas do not allow policies without principals.
cq_group("cq 3", ["policy2", "policy3"], None)

# but user_quota_default allows policies without principals only.
cq_group("cq 4", ["policy1"], "policy2")

# Expect errors like:
#
# Traceback (most recent call last):
#   @stdlib//internal/luci/generators.star: in gen_cq_cfg
#   @stdlib//internal/luci/generators.star: in _cq_config_group
#   ...
# Error: user_quotas: policy 'policy3' has empty `principals`
#
# Traceback (most recent call last):
#   @stdlib//internal/luci/generators.star: in gen_cq_cfg
#   @stdlib//internal/luci/generators.star: in _cq_config_group
#   ...
# Error: cq_quota_policy 'policy2' is used as `user_quota_default`, but has `principals`
