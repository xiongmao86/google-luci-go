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

"""Defines luci.cq_user_quota_config and luci.cq_quota_policy rules."""

load("@stdlib//internal/graph.star", "graph")
load("@stdlib//internal/lucicfg.star", "lucicfg")
load("@stdlib//internal/validate.star", "validate")
load("@stdlib//internal/luci/common.star", "keys", "kinds")
load("@stdlib//internal/luci/lib/cq.star", "cq")

def _cq_user_quota_config(
        ctx,  # @unused
        *,
        cq_group = None,
        policies = None,
        payer = cq.PAYER_CL_OWNER,
        include_optional = False):
    """Defines UserQuotaConfig.

    iUserQuotaConfig can be given to a ConfigGroup to configure per-user
    QuotaPolicy(s) in the group.

    A QuotaPolicy can be configured for a Gerrit user or CrIA group. If there
    are more than one policies for a given user, the user dedicated QuotaPolicy
    is always chosen first, and then, the first matching group, otherwise.

    If there is no QuotaPolicy for a given user, no quota policy will be
    enforced.

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      cq_group: the name of a CQ group to apply the quota config to. Required.
      policies: a list of QuotaPolicy(s). If not specified, no quota policy
        is enforced.
      payer: specifies who pays the quota cost.
        Must be either cq.PAYER_CL_OWNER or cq.PAYER_RUN_TRIGGERER.
      include_optional: If True, optional tryjobs consume tryjob quotas.
        They don't, otherwise.
    """

    # TODO(ddoman): validate each QuotaPolicy in the list.
    policies = validate.list("policies", policies, required = False)
    if payer not in [cq.PAYER_CL_OWNER, cq.PAYER_RUN_TRIGGERER]:
        fail('bad "payer %r": must be either %r or %r' %
             (payer, cq.PAYER_CL_OWNER, cq.PAYER_RUN_TRIGGERER))

    if cq_group == None:
        fail("missing cq_group")

    key = keys.unique(kinds.CQ_USER_QUOTA_CONFIG, cq_group)
    graph.add_node(key, props = {
        "policies": policies,
        "payer": payer,
        "include_optional": validate.bool("include_optional", include_optional),
    })
    if cq_group:
        graph.add_edge(parent = keys.cq_group(cq_group), child = key)

    return graph.keyset(key)

cq_user_quota_config = lucicfg.rule(impl = _cq_user_quota_config)
