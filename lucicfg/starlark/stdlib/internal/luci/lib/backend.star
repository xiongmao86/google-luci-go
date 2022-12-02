# Copyright 2022 The LUCI Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

"""TaskBackend integration settings."""

load("@stdlib//internal/validate.star", "validate")
load(
    "@stdlib//internal/luci/proto.star",
    "buildbucket_pb",
)

def _settings(target, config_json):
    """Specifies how Buildbucket should integrate with TaskBackend.

    Args:
      target: URI for this backend, e.g. "swarming://chromium-swarm". Required.
      config_json: A str dict to be interpreted as JSON encapsulating configuration
        for this backend.

    Returns:
      A populated buildbucket_pb.BuilderConfig.Backend() proto.
    """
    return buildbucket_pb.BuilderConfig.Backend(
        target = validate.string("target", target),
        config_json = json.encode(validate.str_dict("config_json", config_json))
    )

def _validate_settings(attr, settings):
    """Validates the type of a Backend settings proto.

    Args:
      attr: field name with settings, for error messages. Required.
      settings: A proto such as the one returned by backend.settings(...).

    Returns:
      A validated proto, if it's the correct type.
    """
    return validate.type(
        attr,
        settings,
        buildbucket_pb.BuilderConfig.Backend(),
        required = False,
    )

backend = struct(
    settings = _settings,
    validate_settings = _validate_settings,
)
