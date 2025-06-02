# This example includes examples of location_filters that are directly
# specified.

luci.project(
    name = "foo",
)

luci.cq(
    gerrit_listener_type = cq.GERRIT_LISTENER_TYPE_LEGACY_POLLER,
)

luci.cq_group(
    name = "main",
    watch = [
        cq.refset("https://example.googlesource.com/repo"),
    ],
    acls = [
        acl.entry(acl.CQ_COMMITTER, groups = ["committers"]),
        acl.entry(acl.CQ_DRY_RUNNER, groups = ["dry-runners"]),
    ],
)

# Expect configs:
#
# === commit-queue.cfg
# config_groups {
#   name: "main"
#   gerrit {
#     url: "https://example-review.googlesource.com"
#     projects {
#       name: "repo"
#       ref_regexp: "refs/heads/main"
#     }
#   }
#   verifiers {
#     gerrit_cq_ability {
#       committer_list: "committers"
#       dry_run_access_list: "dry-runners"
#     }
#   }
# }
# gerrit_listener_type: GERRIT_LISTENER_TYPE_LEGACY_POLLER
# ===
#
# === project.cfg
# name: "foo"
# ===
#
# === realms.cfg
# realms {
#   name: "@root"
# }
# ===
