ci.defaults.set(
    builder_group = "presubmit.linux",
    cores = 32,
    ssd = True,
    builderless = True,
    executable = ci.DEFAULT_EXECUTABLE,
    execution_timeout = ci.DEFAULT_EXECUTION_TIMEOUT,
    main_console_view = "main",
    os = os.LINUX_DEFAULT,
)
