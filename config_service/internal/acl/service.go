// Copyright 2023 The LUCI Authors.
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

package acl

import (
	"context"
	"errors"
	"fmt"

	cfgcommonpb "go.chromium.org/luci/common/proto/config"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/realms"
)

// CanReadServices checks whether the requester can read the provided services.
//
// Returns a bitmap that maps to the provided services.
func CanReadServices(ctx context.Context, services []string) ([]bool, error) {
	if len(services) == 0 {
		return nil, errors.New("expected non-empty service list, got empty")
	}
	ret := make([]bool, len(services))
	aclCfg, err := getACLCfgCached(ctx)
	if err != nil {
		return nil, err
	}
	for i, srv := range services {
		if srv == "" {
			return nil, fmt.Errorf("got empty service at index %d", i)
		}
		ret[i], err = checkServicePerm(ctx, srv, ReadPermission, aclCfg)
		if err != nil {
			return nil, err
		}
	}
	return ret, nil
}

// CanReadService checks whether the requester can read the config for the
// provided service.
func CanReadService(ctx context.Context, service string) (bool, error) {
	if service == "" {
		return false, errors.New("expected non-empty service, got empty")
	}
	aclCfg, err := getACLCfgCached(ctx)
	if err != nil {
		return false, err
	}
	return checkServicePerm(ctx, service, ReadPermission, aclCfg)
}

// CanValidateService checks whether the requester can validate the config
// for the provided service.
func CanValidateService(ctx context.Context, service string) (bool, error) {
	aclCfg, err := getACLCfgCached(ctx)
	if err != nil {
		return false, err
	}
	// No actions are allowed if no read access to the service.
	switch allowed, err := checkServicePerm(ctx, service, ReadPermission, aclCfg); {
	case err != nil:
		return false, err
	case !allowed:
		return false, nil
	}
	return checkServicePerm(ctx, service, ValidatePermission, aclCfg)
}

// CanReimportService checks whether the requester can reimport the config for
// the provided service.
func CanReimportService(ctx context.Context, service string) (bool, error) {
	aclCfg, err := getACLCfgCached(ctx)
	if err != nil {
		return false, err
	}
	// No actions are allowed if no read access to the service
	switch allowed, err := checkServicePerm(ctx, service, ReadPermission, aclCfg); {
	case err != nil:
		return false, err
	case !allowed:
		return false, nil
	}
	return checkServicePerm(ctx, service, ReimportPermission, aclCfg)
}

func checkServicePerm(ctx context.Context, service string, perm realms.Permission, aclCfg *cfgcommonpb.AclCfg) (bool, error) {
	var equivalentGroup string
	switch perm {
	case ReadPermission:
		equivalentGroup = aclCfg.GetServiceAccessGroup()
	case ValidatePermission:
		equivalentGroup = aclCfg.GetServiceValidationGroup()
	case ReimportPermission:
		equivalentGroup = aclCfg.GetServiceReimportGroup()
	default:
		panic(fmt.Errorf("unknown permission %s", perm))
	}
	switch yes, err := auth.IsMember(ctx, equivalentGroup); {
	case err != nil:
		return false, fmt.Errorf("failed to perform membership check for group %q: %w", equivalentGroup, err)
	default:
		return yes, nil
	}
}
