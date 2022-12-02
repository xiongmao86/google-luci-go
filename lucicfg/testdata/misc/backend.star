def test_backend_can_be_added_to_builder():
    proj = luci.project(
        name = "zzz",
        backend= backend.settings(
            target="target_name",
            config_json={"key": "value"},
            )
    )
    assert(proj)
