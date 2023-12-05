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

"""Defines luci.gcs_allow_list(...) rule."""

load("@stdlib//internal/graph.star", "graph")
load("@stdlib//internal/lucicfg.star", "lucicfg")
load("@stdlib//internal/validate.star", "validate")
load("@stdlib//internal/luci/common.star", "keys")

def _gcs_allow_list(
        ctx,  # @unused
        *,
        users = None,
        buckets = None):
    """GCS allow list authorizes users to access the configured buckets.

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      users: a single user or service account email or a list of emails.
      buckets: a single bucket or a list of GCS buckets to grant the users
        access to.
    """
    if users and type(users) != "list":
        users = [users]
    if buckets and type(buckets) != "list":
        buckets = [buckets]

    rdb_key = keys.resultdb()
    graph.add_node(rdb_key, idempotent = True)
    graph.add_edge(parent = keys.project(), child = rdb_key)

    root_key = keys.gcs_allow_list_root()
    graph.add_node(root_key, idempotent = True)
    graph.add_edge(parent = keys.resultdb(), child = root_key)

    validated_users = validate.str_list("users", users, required = False)
    validated_buckets = validate.str_list("buckets", buckets, required = False)

    entry_key = keys.gcs_allow_list_entry("%s/%s" % (",".join(users), ",".join(buckets)))
    graph.add_node(entry_key, props = {
        "users": validated_users,
        "buckets": validated_buckets,
    })

    graph.add_edge(parent = root_key, child = entry_key)

    return graph.keyset(entry_key)

gcs_allow_list = lucicfg.rule(impl = _gcs_allow_list)
