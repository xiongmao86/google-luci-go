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

# This script is not a load-bearing wall.
# But it is easier to hack on than go code.

die() {
        1>&2 printf '%s\n' "$@"
        exit 1
}

first() {
        printf '%s' "$1"
}

port="$1"
case "$port" in
        '') die 'choose a port' ;;
        *) : 'do nothing' ;;
esac

dir="$(mktemp -d)" || die 'failed to make tempdir'
dir2="$(mktemp -d)" || die 'failed to make tempdir'
"$(first /usr/lib/postgresql/*/bin/initdb)" "$dir" || die 'failed to init'
echo "port = $port" > "$dir"/postgresql.conf || die 'failed to write conf'
echo "unix_socket_directories = '$dir2'" >> "$dir"/postgresql.conf || die 'failed to write conf'
"$(first /usr/lib/postgresql/*/bin/postgres)" -D "$dir" || die 'failed to init'
