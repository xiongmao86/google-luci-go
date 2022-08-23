// Copyright 2022 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package quota

import (
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/quota/quotapb"
)

// Account is a convenience method to make an AccountID tied to this
// application.
//
// Will panic if resourceType is not registered for this Application.
func (a *Application) Account(realm, resourceType, namespace, name string) *quotapb.AccountID {
	if _, ok := a.resources[resourceType]; !ok {
		panic(errors.Reason("application %q does not have resourceType %q", a.id, resourceType).Err())
	}
	return &quotapb.AccountID{
		AppId:        a.id,
		Realm:        realm,
		ResourceType: resourceType,
		Namespace:    namespace,
		Name:         name,
	}
}

// Policy is a convenience method to make an AccountID tied to this
// application.
func (a *Application) Policy(realm, version, name string) *quotapb.PolicyID {
	return &quotapb.PolicyID{
		AppId:   a.id,
		Realm:   realm,
		Version: version,
		Name:    name,
	}
}

// UpdateOp is a convenience function to return an UpdateOp.
func UpdateOp(aid *quotapb.AccountID, pid *quotapb.PolicyID, delta int64) *quotapb.UpdateOp {
	return &quotapb.UpdateOp{
		Account: aid,
		Policy:  pid,
		Delta:   delta,
	}
}

// UnboundedUpdateOp is a convenience function to return an UpdateOp with
// IgnorePolicyBounds=true.
func UnboundedUpdateOp(aid *quotapb.AccountID, pid *quotapb.PolicyID, delta int64) *quotapb.UpdateOp {
	return &quotapb.UpdateOp{
		Account:            aid,
		Policy:             pid,
		Delta:              delta,
		IgnorePolicyBounds: true,
	}
}

// SetDefaultOp is a convenience function to return a ResetOp in DEFAULT mode.
func SetDefaultOp(aid *quotapb.AccountID, pid *quotapb.PolicyID) *quotapb.ResetOp {
	return &quotapb.ResetOp{
		Account: aid,
		Policy:  pid,
		Mode:    quotapb.ResetOp_DEFAULT,
	}
}

// SetLimitOp is a convenience function to return a ResetOp in LIMIT mode.
func SetLimitOp(aid *quotapb.AccountID, pid *quotapb.PolicyID) *quotapb.ResetOp {
	return &quotapb.ResetOp{
		Account: aid,
		Policy:  pid,
		Mode:    quotapb.ResetOp_LIMIT,
	}
}

// SetOp is a convenience function to return a SetOp.
func SetOp(aid *quotapb.AccountID, pid *quotapb.PolicyID, value int64) *quotapb.SetOp {
	return &quotapb.SetOp{
		Account: aid,
		Policy:  pid,
		Value:   value,
	}
}

// UnboundedSetOp is a convenience function to return a SetOp with
// IgnorePolicyBounds=true.
func UnboundedSetOp(aid *quotapb.AccountID, pid *quotapb.PolicyID, value int64) *quotapb.SetOp {
	return &quotapb.SetOp{
		Account:            aid,
		Policy:             pid,
		Value:              value,
		IgnorePolicyBounds: true,
	}
}
