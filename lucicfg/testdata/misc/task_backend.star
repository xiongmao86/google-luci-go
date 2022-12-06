def test_backend_can_be_added_to_builder():
    backend = luci.task_backend(
        name = "test",
        target = "target_name",
        defaults = {
            "config_json": {"key": "value"},
        },
    )
    proj = luci.builder(
        name = "zzz",
        task_backend = "test",
    )
    assert(proj)
