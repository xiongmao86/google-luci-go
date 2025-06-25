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

print_info() {
    go version -m "$1"
}

upload() {
    local -r name=$1
    local -r build_platform=linux-amd64
    local target_os=$(print_info $name | awk -F= '/GOOS/ {print $2}')
    if [[ $target_os == darwin ]]; then
        target_os=mac
    fi
    local -r target_arch=$(print_info $name | awk -F= '/GOARCH/ {print $2}')
    local -r target_platform=$target_os-$target_arch
    local -r rev=$(print_info $name | awk -F= '/vcs.revision/ {print $2}')
    local -r go_ver=$(go version $name | cut -d' ' -f2)

    tmp=$(mktemp -d)
    cp -t "$tmp" "$name"

    cipd create \
         -name "infra/tools/luci/git-credential-luci-custom-u2f/${target_platform}" \
         -ref latest \
         -tag "git_revision:$rev" \
         -tag "build_host_platform:${build_platform}" \
         -tag "go_version:${go_ver}" -in "$tmp"

    rm -r "$tmp"
}

GOOS=darwin GOARCH=amd64 go build -tags=hidraw
upload git-credential-luci

GOOS=darwin GOARCH=arm64 go build -tags=hidraw
upload git-credential-luci

GOOS=windows GOARCH=amd64 go build -tags=hidraw
upload git-credential-luci.exe

GOOS=linux GOARCH=amd64 go build -tags=hidraw
upload git-credential-luci

GOOS=linux GOARCH=arm64 go build -tags=hidraw
upload git-credential-luci
