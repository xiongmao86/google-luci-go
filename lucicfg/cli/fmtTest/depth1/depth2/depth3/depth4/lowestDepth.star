ci.defaults.set(
    builderless = True,
    main_console_view = "main",
    ssd = True,
    builder_group = "presubmit.linux",
    cores = 32,
    executable = ci.DEFAULT_EXECUTABLE,
    execution_timeout = ci.DEFAULT_EXECUTION_TIMEOUT,
    os = os.LINUX_DEFAULT,
)
