#!/bin/bash
# Copyright 2025 The LUCI Authors.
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

set -euo pipefail

script_dir=$( dirname $(readlink -f "$0") )
luci_go_dir=$( cd "$script_dir" && readlink -f "../../../../" )
infra_go_dir=$( cd "$luci_go_dir" && readlink -f "../../../" )
export PATH=$HOME/depot_tools:$PATH
eval `${infra_go_dir}/env.py` >> /dev/stderr
echo "******* Running sk plugin." >> /dev/stderr
echo "******* Environment:" >> /dev/stderr
export >> /dev/stderr
cd $luci_go_dir
go run ./auth/client/cmd/luci-ssh-sk-plugin/main.go
