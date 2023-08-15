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

	realm         = "realm"
	defaultPolicy = "default"

	// Default lifetime of a quota account.
	accountLifeTimeSeconds = 60 * 60 * 24 * 2 // 2 days
)

// Manager manages the quota accounts for CV users.
type Manager struct {
	qapp SrvQuota
}

// SrvQuota manages quota
type SrvQuota interface {
	LoadPoliciesAuto(ctx context.Context, realm string, cfg *quotapb.PolicyConfig) (*quotapb.PolicyConfigID, error)
}

// DebitRunQuota debits the run quota from a given user's account.
func (qm *Manager) DebitRunQuota(ctx context.Context) (*quotapb.OpResult, error) {
	return nil, nil
}

// CreditRunQuota credits the run quota into a given user's account.
func (qm *Manager) CreditRunQuota(ctx context.Context) (*quotapb.OpResult, error) {
	return nil, nil
}

// DebitTryjobQuota debits the tryjob quota from a given user's account.
func (qm *Manager) DebitTryjobQuota(ctx context.Context) (*quotapb.OpResult, error) {
	return nil, nil
}

// CreditTryjobQuota credits the tryjob quota into a given user's account.
func (qm *Manager) CreditTryjobQuota(ctx context.Context) (*quotapb.OpResult, error) {
	return nil, nil
}

// runPolicyKey is a helper to generate run quota policy key.
func runPolicyKey(project, configName, name string) *quotapb.PolicyKey {
	return &quotapb.PolicyKey{
		Namespace:    project,
		Name:         configName + "|" + name,
		ResourceType: runResource,
	}
}

// runPolicyEntry is a helper to generate a run quota policy entry.
func runPolicyEntry(polkey *quotapb.PolicyKey, limit uint64) *quotapb.PolicyConfig_Entry {
	return &quotapb.PolicyConfig_Entry{
		Key: polkey,
		Policy: &quotapb.Policy{
			Default: 0,
			Limit:   limit,
			Lifetime: &durationpb.Duration{
				Seconds: accountLifeTimeSeconds,
			},
		},
	}
}

// getRunQuotaPolicies is a a helper to format run quota policies for the given config groups.
func getRunQuotaPolicies(project string, configGroups []*prjcfg.ConfigGroup) []*quotapb.PolicyConfig_Entry {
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
			//  will be handled by setting `IGNORE_POLICY_BOUNDS` for each
			// quota op.
			var runLimitVal uint64 = 0
			if !runLimit.GetMaxActive().GetUnlimited() {
				runLimitVal = uint64(runLimit.GetMaxActive().GetValue())
			}

			polkey := runPolicyKey(project, config.GetName(), userLimit.Name)
			policies = append(policies, runPolicyEntry(polkey, runLimitVal))
		}

		// Add default run quota policy.
		defaultConfig := config.GetUserLimitDefault()
		if defaultConfig == nil {
			continue
		}

		defaultRunLimit := defaultConfig.GetRun()
		if defaultRunLimit == nil {
			continue
		}

		// default limit is set to 0 when unlimited = True || not configured.
		// Accounts using this policy will set `IGNORE_POLICY_BOUNDS` for each
		// quota op.
		var defaultRunLimitVal uint64 = 0
		if !defaultRunLimit.GetMaxActive().GetUnlimited() {
			defaultRunLimitVal = uint64(defaultRunLimit.GetMaxActive().GetValue())
		}

		defaultkey := runPolicyKey(project, config.GetName(), defaultPolicy)
		policies = append(policies, runPolicyEntry(defaultkey, defaultRunLimitVal))
	}

	return policies
}

// WritePolicy writes lucicfg updates to the srvquota policies.
func (qm *Manager) WritePolicy(ctx context.Context, project string) error {
	// Get all config groups.
	meta, err := prjcfg.GetLatestMeta(ctx, project)
	if err != nil {
		return err
	}

	configGroups, err := meta.GetConfigGroups(ctx)
	if err != nil {
		return err
	}

	// Load policies into server/quota.
	_, err = qm.qapp.LoadPoliciesAuto(ctx, realm, &quotapb.PolicyConfig{
		Policies: getRunQuotaPolicies(project, configGroups),
	})

	return err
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
