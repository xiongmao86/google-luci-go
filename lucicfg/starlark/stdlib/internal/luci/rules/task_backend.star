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

load("@stdlib//internal/graph.star", "graph")
load("@stdlib//internal/lucicfg.star", "lucicfg")
load("@stdlib//internal/validate.star", "validate")
load("@stdlib//internal/luci/common.star", "keys")

def _task_backend(
        name = None,
        target = None,
        config_json = None):
    """Specifies how Buildbucket should integrate with TaskBackend.

    Args:
      name: name of the task backedn
      target: URI for this backend, e.g. "swarming://chromium-swarm". Required.
      config_json: A str dict to be interpreted as JSON encapsulating configuration
        for this backend.
    """
    key = keys.task_backend()
    graph.add_node(key, props = {
        "name": validate.string("name", name),
        "target": validate.string("target", target),  # use validate.hostname()?
        "config_json": json.encode(validate.str_dict("config_json", config_json)),
    })
    return graph.keyset(key)

task_backend = lucicfg.rule(impl = _task_backend)
