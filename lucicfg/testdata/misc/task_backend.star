def test_backend_can_be_added_to_builder():
    luci.project(
        name = "test",
        buildbucket = "cr-buildbucket.appspot.com",
        swarming = "chromium-swarm.appspot.com",
    )
    luci.bucket(
        name = "ci"
    )

    luci.task_backend(
        target = "target_name",
        config_json = {"key": "value"},
    )
    bldr = luci.builder(
        name = "builder1",
        bucket = "ci",
        executable = luci.recipe(
            name = "recipe",
            cipd_package = "cipd/package",
            cipd_version = "refs/version",
        ),
        task_backend = "target_name",
    )
    # assert(bldr.task_backend)
    # assert(bldr.task_backend == test_backend)

test_backend_can_be_added_to_builder()