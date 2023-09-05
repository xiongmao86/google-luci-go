// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package quota

import (
	"context"
	"sync"

	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/run/impl/state"
	"go.chromium.org/luci/server/auth"
	srvquota "go.chromium.org/luci/server/quota"
	"go.chromium.org/luci/server/quota/quotapb"
	"google.golang.org/protobuf/types/known/durationpb"
)

var qinit sync.Once
var qapp SrvQuota

const (
	// Resource types that the quota can use.
	runResource    = "runs"
	tryjobResource = "tryjobs"

	defaultPolicy = "default"

	// Default lifetime of a quota account.
	accountLifeTimeSeconds = 60 * 60 * 24 * 3 // 3 days
)

// Manager manages the quota accounts for CV users.
type Manager struct {
	qapp SrvQuota
}

// SrvQuota manages quota
type SrvQuota interface {
	LoadPoliciesAuto(ctx context.Context, realm string, cfg *quotapb.PolicyConfig) (*quotapb.PolicyConfigID, error)
	AccountID(realm, namespace, name, resourceType string) *quotapb.AccountID
}

// DebitRunQuota debits the run quota from a given user's account.
func (qm *Manager) DebitRunQuota(ctx context.Context, rs *state.RunState) (*quotapb.OpResult, error) {
	return qm.runQuotaOp(ctx, rs, requestId(string(rs.Run.ID), "debit"), -1)
}

// CreditRunQuota credits the run quota into a given user's account.
func (qm *Manager) CreditRunQuota(ctx context.Context, rs *state.RunState) (*quotapb.OpResult, error) {
	return qm.runQuotaOp(ctx, rs, requestId(string(rs.Run.ID), "credit"), 1)
}

// DebitTryjobQuota debits the tryjob quota from a given user's account.
func (qm *Manager) DebitTryjobQuota(ctx context.Context) (*quotapb.OpResult, error) {
	return nil, nil
}

// CreditTryjobQuota credits the tryjob quota into a given user's account.
func (qm *Manager) CreditTryjobQuota(ctx context.Context) (*quotapb.OpResult, error) {
	return nil, nil
}

// runQuotaOp updates the run quota for the given run state by the given delta.
func (qm *Manager) runQuotaOp(ctx context.Context, rs *state.RunState, requestId string, delta int64) (*quotapb.OpResult, error) {
	policyKey, err := qm.findRunPolicy(ctx, rs)
	if err != nil {
		return nil, err
	}

	res, err := srvquota.ApplyOps(ctx, requestId, []*quotapb.Op{
		{
			AccountId: qm.qapp.AccountID(rs.Run.ID.LUCIProject(), rs.Run.ConfigGroupID.Name(), rs.Run.Owner.Value(), runResource),
			PolicyId: &quotapb.PolicyID{
				Key: policyKey,
			},
			RelativeTo: quotapb.Op_CURRENT_BALANCE,
			Delta:      delta,
			Options:    uint32(quotapb.Op_IGNORE_POLICY_BOUNDS),
		},
	})

	if err != nil {
		return nil, err
	}

	return res.Results[0], nil
}

// requestId contructs the idempotent requestId for the quota operation.
func requestId(RunID, op string) string {
	return RunID + "/" + op
}

// findRunPolicy returns the PolicyKey for the given run state.
func (qm *Manager) findRunPolicy(ctx context.Context, rs *state.RunState) (*quotapb.PolicyKey, error) {
	cfgGroup, err := prjcfg.GetConfigGroup(ctx, rs.Run.ID.LUCIProject(), rs.Run.ConfigGroupID)
	if err != nil {
		return nil, err
	}

	config := cfgGroup.Content
	if config == nil {
		return nil, nil
	}

	user := rs.Run.Owner
	for _, userLimit := range config.GetUserLimits() {
		runLimit := userLimit.GetRun()
		if runLimit == nil {
			continue
		}

		switch result, err := auth.GetState(ctx).DB().IsMember(ctx, user, userLimit.GetPrincipals()); {
		case err != nil:
			return nil, err
		case result:
			return runPolicyKey(config.GetName(), userLimit.GetName()), nil
		}
	}

	// Check default run limit if user is not a part of any defined user limit groups.
	defaultRunLimit := config.GetUserLimitDefault().GetRun()
	if defaultRunLimit != nil {
		return runPolicyKey(config.GetName(), defaultPolicy), nil
	}

	// No limits configured for this user.
	return nil, nil
}

// runPolicyKey is a helper to generate run quota policy key.
func runPolicyKey(configName, name string) *quotapb.PolicyKey {
	return &quotapb.PolicyKey{
		Namespace:    configName,
		Name:         name,
		ResourceType: runResource,
	}
}

// runPolicyEntry is a helper to generate a run quota policy entry.
func runPolicyEntry(polkey *quotapb.PolicyKey, limit uint64) *quotapb.PolicyConfig_Entry {
	return &quotapb.PolicyConfig_Entry{
		Key: polkey,
		Policy: &quotapb.Policy{
			Default: limit,
			Limit:   limit,
			Lifetime: &durationpb.Duration{
				Seconds: accountLifeTimeSeconds,
			},
		},
	}
}

// makeRunQuotaPolicies is a a helper to format run quota policies for the given config groups.
func makeRunQuotaPolicies(project string, configGroups []*prjcfg.ConfigGroup) []*quotapb.PolicyConfig_Entry {
	var policies []*quotapb.PolicyConfig_Entry

	for _, configGroup := range configGroups {
		config := configGroup.Content
		if config == nil {
			continue
		}

		for _, userLimit := range config.GetUserLimits() {
			runLimit := userLimit.GetRun()
			if runLimit == nil {
				continue
			}

			// limit is set to 0 when unlimited = True. The unlimited attribute
			// will be handled by setting `IGNORE_POLICY_BOUNDS` for each
			// quota op.
			runLimitVal := uint64(runLimit.GetMaxActive().GetValue())
			polkey := runPolicyKey(config.GetName(), userLimit.GetName())

			policies = append(policies, runPolicyEntry(polkey, runLimitVal))
		}

		// Add default run quota policy.
		defaultRunLimit := config.GetUserLimitDefault().GetRun()
		if defaultRunLimit == nil {
			continue
		}

		// default limit is set to 0 when unlimited = True || not configured.
		// Accounts using this policy will set `IGNORE_POLICY_BOUNDS` for each
		// quota op.
		defaultRunLimitVal := uint64(defaultRunLimit.GetMaxActive().GetValue())
		defaultkey := runPolicyKey(config.GetName(), defaultPolicy)

		policies = append(policies, runPolicyEntry(defaultkey, defaultRunLimitVal))
	}

	return policies
}

// WritePolicy writes lucicfg updates to the srvquota policies.
func (qm *Manager) WritePolicy(ctx context.Context, project string) (*quotapb.PolicyConfigID, error) {
	// Get all config groups.
	meta, err := prjcfg.GetLatestMeta(ctx, project)
	if err != nil {
		return nil, err
	}

	configGroups, err := meta.GetConfigGroups(ctx)
	if err != nil {
		return nil, err
	}

	runQuotaPolicies := makeRunQuotaPolicies(project, configGroups)
	if runQuotaPolicies == nil {
		return nil, nil
	}

	// Load policies into server/quota.
	return qm.qapp.LoadPoliciesAuto(ctx, project, &quotapb.PolicyConfig{
		Policies: runQuotaPolicies,
	})
}

// NewManager creates a new quota manager.
func NewManager() *Manager {
	qinit.Do(func() {
		qapp = srvquota.Register("cv", &srvquota.ApplicationOptions{
			ResourceTypes: []string{runResource, tryjobResource},
		})
	})
	return &Manager{qapp: qapp}
}
