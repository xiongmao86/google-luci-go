# LUCI CV Command Line utils

LUCI Change Verifier provides a command line interface `luci-cv` intended
for developers to debug CV configurations and service implementations.

As of October 2021, the only available subcommand is `match-config`.

## match-config

This subcommand allows the user to test a local `commit-queue.cfg` file and
determine the config groups within it, that one or more CLs would match given
their URLs.

Note that any CL expected to be processed by CV should match exactly one such
config group.

### Getting the `luci-cv` CLI binary.

There are two ways of getting the latest version of the binary at the moment:

 - Building it yourself from this package.
 - Getting it from [CIPD](https://chrome-infra-packages.appspot.com/p/infra/tools/luci-cv)
   e.g. via a command such as:

       cipd ensure -ensure-file - -root cv-cli <<< 'infra/tools/luci-cv/${platform} latest

For the appropriate syntax and flags information refer to the binary's online
documentation. i.e. `luci-cv help match-config`.
