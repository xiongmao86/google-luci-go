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

"""Defines luci.resultdb_gcs_allow_list(...) rule."""

load("@stdlib//internal/graph.star", "graph")
load("@stdlib//internal/lucicfg.star", "lucicfg")
load("@stdlib//internal/validate.star", "validate")
load("@stdlib//internal/luci/common.star", "keys")

def _resultdb_gcs_allow_list(
        ctx,  # @unused
        *,
        users = None,
        gcs_buckets = None):
    """ResultDB GCS allow list authorizes users to upload ResultDB artifacts located in any of the given GCS buckets.

    In particular, ResultDB will use this config to check that the user sending
    the create artifacts request is uploading artifacts with GCS URIs that
    reference only the allowed GCS buckets.

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      users: a single user or service account email or a list of emails.
      gcs_buckets: a single bucket or a list of GCS buckets to grant the users
        access to.
    """
    if users and type(users) != "list":
        users = [users]
    if gcs_buckets and type(gcs_buckets) != "list":
        gcs_buckets = [gcs_buckets]

    root_key = keys.resultdb_gcs_allow_list_root()
    graph.add_node(root_key, idempotent = True)
    graph.add_edge(parent = keys.project(), child = root_key)

    validated_users = validate.str_list("users", users, required = True)
    validated_gcs_buckets = validate.str_list("gcs_buckets", gcs_buckets, required = True)

    for user in validated_users:
        for bucket in validated_gcs_buckets:
            entry_key = keys.resultdb_gcs_allow_list_entry("(%s, %s)" % (user, bucket))
            graph.add_node(entry_key, props = {
                "user": user,
                "bucket": bucket,
            }, idempotent = True)
            graph.add_edge(parent = root_key, child = entry_key)

    return graph.keyset(root_key)

resultdb_gcs_allow_list = lucicfg.rule(impl = _resultdb_gcs_allow_list)
