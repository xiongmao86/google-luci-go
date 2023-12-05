luci.project(
    name = "proj",
)

luci.resultdb_gcs_allow_list(
    users = ["b2@example.com", "b1@example.com"],
    gcs_buckets = "proj-test-logs-b",
)

luci.resultdb_gcs_allow_list(
    users = ["d1@example.com", "d2@example.com"],
    gcs_buckets = ["proj-test-logs-d2", "proj-test-logs-d1"],
)

luci.resultdb_gcs_allow_list(
    users = "a@example.com",
    gcs_buckets = "proj-test-logs-a",
)

luci.resultdb_gcs_allow_list(
    users = "c@example.com",
    gcs_buckets = ["proj-test-logs-c1", "proj-test-logs-c2"],
)

# Expect configs:
#
# === luci-resultdb.cfg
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
