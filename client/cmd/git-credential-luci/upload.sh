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
set -eux

name=git-credential-luci

print_info() {
    go version -m "$name"
}

build_platform=linux-amd64
target_platform=$(print_info | awk -F= '/GOOS/ {print $2}')-$(print_info | awk -F= '/GOARCH/ {print $2}')
rev=$(print_info | awk -F= '/vcs.revision/ {print $2}')
go_ver=$(go version $name | cut -d' ' -f2)

tmp=$(mktemp -d)
cp -t "$tmp" "$name"

cipd create \
     -name "infra/tools/luci/${name}-custom-u2f/${target_platform}" \
     -ref latest \
     -tag "git_revision:$rev" \
     -tag "build_host_platform:${build_platform}" \
     -tag "go_version:${go_ver}" -in "$tmp"

rm -r "$tmp"
