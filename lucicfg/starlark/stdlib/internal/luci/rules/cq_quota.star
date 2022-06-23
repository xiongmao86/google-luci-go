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

"""Defines luci.cq_user_quota_config(...) rule."""

load("@stdlib//internal/graph.star", "graph")
load("@stdlib//internal/lucicfg.star", "lucicfg")
load("@stdlib//internal/validate.star", "validate")
load("@stdlib//internal/luci/common.star", "keys", "kinds")
load("@stdlib//internal/luci/lib/cq.star", "cq", "cqimpl")

def _cq_user_quota_config(
        ctx,  # @unused
        *,
        cq_group = None,
        policies = None,
        payer = cq.PAYER_CL_OWNER,
        include_optional = False):
    """Defines UserQuotaConfig.

    UserQuotaConfig defines QuotaPolicy(s) for Gerrit users. A QuotaPolicy
    can be configured for specific Gerrit users or CrIA to apply the policy
    to all the members.

    If there are both user-specific and CrIA QuotaPolicy(s) for a given user,
    the user-specific QuotaPolicy is always applied.

    If there are more than one CrIA QuotaPolicy(s) for a given user, the first
    matching policy is applied.

    Args:
      ctx: the implicit rule context, see lucicfg.rule(...).
      cq_group: the name of a CQ group to apply the quota config to. Required.
      policies: a list of QuotaPolicy(s). If not specified, no quota policy
        will be enforced.
      payer: specifies who pays the quota cost. Must be either cq.PAYER_CL_OWNER
        or cq.PAYER_RUN_TRIGGERER.
      include_optional: If True, optional tryjobs will consume tryjob quotas.
        Otherwise, they won't.
    """
    cq_group = validate.string("cq_group", cq_group, required = True)
    policies = validate.list("policies", policies, required = False)
    for idx, p in enumerate(policies):
        # If None is given in policies, Required = True would fail with
        # "missing required field policies[x]", which would not be
        # understandable immediately.
        #
        # Hence, check and fail here.
        if p == None:
            fail('bad "policies[%d]": got None, want cq.quota_policy' % idx)
        cqimpl.validate_quota_policy("policies[%d]" % idx, p)

    if payer not in [cq.PAYER_CL_OWNER, cq.PAYER_RUN_TRIGGERER]:
        fail('bad "payer %r": must be either %r or %r' %
             (payer, cq.PAYER_CL_OWNER, cq.PAYER_RUN_TRIGGERER))

    #key = keys.unique(kinds.CQ_USER_QUOTA_CONFIG, cq_group)
    key = keys.cq_user_quota_config(cq_group)
    graph.add_node(key, props = {
        "policies": policies,
        "payer": payer,
        "include_optional": validate.bool("include_optional", include_optional),
    })
    graph.add_edge(parent = keys.cq_group(cq_group), child = key)

    return graph.keyset(key)

cq_user_quota_config = lucicfg.rule(impl = _cq_user_quota_config)
