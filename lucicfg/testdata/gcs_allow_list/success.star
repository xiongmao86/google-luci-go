luci.project(
    name = "proj",
)

luci.resultdb()

luci.gcs_allow_list(
    users = "a@example.com",
    buckets = "proj-test-logs-a",
)

luci.gcs_allow_list(
    users = ["b1@example.com", "b2@example.com"],
    buckets = "proj-test-logs-b",
)

luci.gcs_allow_list(
    users = "c@example.com",
    buckets = ["proj-test-logs-c1", "proj-test-logs-c2"],
)

luci.gcs_allow_list(
    users = ["d1@example.com", "d2@example.com"],
    buckets = ["proj-test-logs-d1", "proj-test-logs-d2"],
)

# Expect configs:
#
# === project.cfg
# name: "proj"
# ===
#
# === realms.cfg
# realms {
#   name: "@root"
# }
# ===
#
# === resultdb.cfg
# gcs_allow_list {
#   users: "a@example.com"
#   buckets: "proj-test-logs-a"
# }
# gcs_allow_list {
#   users: "b1@example.com"
#   users: "b2@example.com"
#   buckets: "proj-test-logs-b"
# }
# gcs_allow_list {
#   users: "c@example.com"
#   buckets: "proj-test-logs-c1"
#   buckets: "proj-test-logs-c2"
# }
# gcs_allow_list {
#   users: "d1@example.com"
#   users: "d2@example.com"
#   buckets: "proj-test-logs-d1"
#   buckets: "proj-test-logs-d2"
# }
# ===
