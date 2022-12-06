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

load("@stdlib//internal/luci/common.star", "kinds")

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


test_backend_can_be_added_to_builder()