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
        principals = None,
        run_limits = None,
        tryjob_limits = None):
    """Defines a quota policy with run and tryjob limits for users and groups.

    When CV creates a Run and triggers tryjobs, it looks up the QuotaPolicy
    applicable for the Run and blocks processing the Run or triggering
    the tryjobs.

    cq_quota_policy(...) can be passed onto cq_group(...), and
    the interpretation could differ, depending on to which cq_group param it was
    given. Find cq_group(...) for more details.

    A cq_quota_policy(...) can be used in multiple cq_group(s), but can be
    given only one time in each config group. However, it doesn't mean that
    the quota usages and balances are shared across all the cq_group(s).
    A cq_quota_policy is just a template, and each cq_group maintains an own
    storage for the quota usages and balances.

    A cq_quota_policy is identified by the name, and cannot be used more than
    once in each cq_group. For example, a cq_quota_policy can only be set in
    either `user_quotas` or `user_quota_default`, not both.

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      name: the name of the policy to configure.
        Must be unqiue in the LUCI project.
        Must match regex '^[0-9A-Za-z][0-9A-Za-z\\.\\-@_+]{0,511}$'.
        Required.
      principals: a list of principals to apply the QuotaPolicy to.
        Each entry can be either an identity string "user:<email>" or
        a LUCI group reference "group:<name>".
      run_limits: Run limits to apply. See cq.run_limits(...) for more details.
        If omitted, unlimited run quotas are granted to the principals.
      tryjob_limits: Tryjob limits to apply. See cq.tryjob_limits(...) for more
        details. If omitted, unlimited tryjob quotas are granted to
        the principals.
    """
    name = validate.string(
        "name",
        name,
        required = True,
        regexp = "^[0-9A-Za-z][0-9A-Za-z.\\-@_+]{0,511}$",
    )
    principals = validate.list("principals", principals, required = False)
    for i in range(0, len(principals)):
        validate.string("principals[%d]" % i, principals[i], required = True, regexp = "^(user|group):.+")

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
