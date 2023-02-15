#!/bin/bash

# Copyright 2023 The LUCI Authors.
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

if [ "$#" -ne 1 ]; then
      echo "Usage: $0 CL-link"
fi

url=$(echo "$1" | sed -e 's,https://,,g')
g_host=$(echo "$url" | awk -F'.' '{ printf("%s.googlesource.com\n", $1) }')
if [ "$g_host" == "" ]; then
  echo "failed to extract the Gerrit host"
  exit 1
fi

cl_num=$(echo "$url" | sed -e "s,.*/+/\([0-9]*\).*,\1,g")
if [ "$cl_num" == "" ]; then
  echo "failed to extract the CL num"
  exit 1
fi

eid="gerrit/$g_host/$cl_num"
req="{
  \"cl\": {
    \"external_id\": \"$eid\"
  }
}"

jquery='
  .runs[] | {
    "id": .id,
    "console": ("https://luci-change-verifier.appspot.com/ui/run/"+.id),
    "mode": .mode,
    "status": .status,
    "end_time": .endTime | (split(".")[0] + "Z") | fromdate |
      strflocaltime("%Y-%m-%dT%H:%M:%S %Z"),
          "cls": [.cls[] | {(.externalId): ("ps#"+(.detail.patchset|tostring)) }],
    }
'
echo "$req" | prpc call luci-change-verifier.appspot.com \
  cv.internal.rpc.admin.api.Admin.SearchRuns | jq "$jquery"
