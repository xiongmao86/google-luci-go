luci.project(
    name = "proj",
    buildbucket = "cr-buildbucket.appspot.com",
    swarming = "chromium-swarm.appspot.com",
    scheduler = "luci-scheduler.appspot.com",
)
luci.recipe(
    name = "noop",
    cipd_package = "noop",
)
luci.bucket(name = "b")
luci.builder(
    name = "clashing name",
    bucket = "b",
    executable = "noop",
)
luci.gitiles_poller(
    name = "clashing name",
    bucket = "b",
    repo = "https://noop.com",
)

# TODO: Is it correct that this no longer causes an error?
