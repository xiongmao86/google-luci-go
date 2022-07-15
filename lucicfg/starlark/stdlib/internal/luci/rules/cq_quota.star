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

"""Defines luci.cq_quota_policy(...) rule."""

load("@stdlib//internal/graph.star", "graph")
load("@stdlib//internal/lucicfg.star", "lucicfg")
load("@stdlib//internal/validate.star", "validate")
load("@stdlib//internal/luci/common.star", "keys")

def _cq_quota_policy(
        ctx,  # @unused
        *,
        name = None,
        users = None,
        groups = None,
        run_limits = None,
        tryjob_limits = None):
    """Defines a quota policy with run and tryjob limits for users and groups.

    When CV creates a Run it looks up an applicable quota policy, and blocks
    processing the Run or triggering tryjobs, if the reamining quota balance
    is insufficient.

    cq_quota_policy(...) constructs a QuotaPolicy which specifies run and tryjob
    limits for given users and groups. It can be specified in cq_group(s). Find
    cq_group(...) for more details.

    A QuotaPolicy can be specified in multiple cq_group(s), but it doesn't mean
    that the quota usages and balances are shared across all the cq_group(s).
    Each cq_group maintains an own storage for the quota balances.

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      name: the name of the policy to configure.
        Must be unqiue in the LUCI project.
        Must match regex '^[0-9A-Za-z][0-9A-Za-z\\.\\-@_+]{0,511}$'.
        Required.

      users: a list of user identities, which is an email typically, to apply
        the quota policy to.
      groups: a list of chrome infra auth group names to appliy the quota policy
        to.
      run_limits: Run limits to apply. See cq.run_limits(...) for more details.
        If omitted, unlimited run quotas are granted to the users and groups.
      tryjob_limits: Tryjob limits to apply. See cq.tryjob_limits(...) for more
        details. If omitted, unlimited tryjob quotas are granted to
        the users and groups.
    """
    name = validate.string(
        "name",
        name,
        required = True,
        regexp = "^[0-9A-Za-z][0-9A-Za-z.\\-@_+]{0,511}$",
    )

    principals = []
    users = validate.list("users", users, required = False)
    groups = validate.list("groups", groups, required = False)

    for i in range(0, len(users)):
        p = "user:%s" % validate.string("users[%d]" % i, users[i], required = True)
        principals.append(p)

    for i in range(0, len(groups)):
        p = "group:%s" % validate.string("groups[%d]" % i, groups[i], required = True)
        principals.append(p)

    # TODO(ddoman): validate run_limits and tryjob_limits

    key = keys.cq_quota_policy(name)
    graph.add_node(key, props = {
        "name": name,
        "principals": principals,
        "run_limits": run_limits,
        "tryjob_limits": tryjob_limits,
    })

    # This is used to detect cq_quota_policy nodes that aren't connected to
    # any cq_group. Such orphan nodes aren't allowed.
    graph.add_node(keys.cq_quota_policies_root(), idempotent = True)
    graph.add_edge(parent = keys.cq_quota_policies_root(), child = key)

    return graph.keyset(key)

cq_quota_policy = lucicfg.rule(impl = _cq_quota_policy)
