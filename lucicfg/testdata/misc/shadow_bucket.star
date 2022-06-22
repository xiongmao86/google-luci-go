luci.project(
    name = "zzz",
    buildbucket = "cr-buildbucket.appspot.com",
)
luci.bucket(name = "bucket")
luci.bucket(name = "shadow", shadows = "bucket")

# Expect configs:
#
# === cr-buildbucket.cfg
# buckets {
#   name: "bucket"
#   shadow: "shadow"
# }
# buckets {
#   name: "shadow"
# }
# ===
#
# === project.cfg
# name: "zzz"
# ===
#
# === realms.cfg
# realms {
#   name: "@root"
# }
# realms {
#   name: "bucket"
# }
# realms {
#   name: "shadow"
# }
# ===
