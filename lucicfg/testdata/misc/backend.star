luci.project(
    name = "zzz",
    backend= backend.settings(
        target="target_name", 
        config_json={"key": "value"},
        )
)