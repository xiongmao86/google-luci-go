// Copyright 2020 The LUCI Authors.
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

package permissions

import (
	"context"

	"google.golang.org/grpc/codes"
	"go.chromium.org/luci/grpc/grpcutil"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/trace"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/realms"
	"go.chromium.org/luci/server/span"
)

type AccessLevel int

const (
	// The access level is invalid; either an error occurred when checking the
	// user's access, or the user does not have any kind of access to data in the
	// realms of the invocations being queried.
	AccessLevelInvalid AccessLevel = iota;
	// Simplified Access Level 1. The user has access to metadata only, such as
	// pass/fail status of tests, test IDs and sanitised failure reasons.
	AccessLevelSAL1
	// The user has access to all data in the realms of the invocations being
	// queried.
	AccessLevelUnrestricted
)

func DetermineAccessLevel(ctx context.Context, ids invocations.IDSet,
	unrestricted []realms.Permission, restricted []realms.Permission) (a AccessLevel, err error) {
	if len(ids) == 0 {
		return AccessLevelInvalid, nil
	}

	ctx, ts := trace.StartSpan(ctx, "resultdb.permissions.DetermineAccessLevel")
	defer func() { ts.End(err) }()

	realms, err := invocations.ReadRealms(span.Single(ctx), ids)
	if err != nil {
		return AccessLevelInvalid, err
	}

	// Check for unrestricted access
	err = verifyRealms(ctx, realms, unrestricted...)
	if err == nil {
		return AccessLevelUnrestricted, nil
	} else if grpcutil.Code(err) != codes.PermissionDenied {
		// an unexpected error occurred - exit early
		return AccessLevelInvalid, err
	}

	// The user does not have unrestricted access; check for SAL1 access
	err = verifyRealms(ctx, realms, restricted...)
	if err == nil {
		return AccessLevelSAL1, nil
	}

	return AccessLevelInvalid, err
}

func DetermineAccessLevelByName(ctx context.Context, invNames []string,
	unrestricted []realms.Permission, restricted []realms.Permission) (AccessLevel, error) {
	ids, err := invocations.ParseNames(invNames)
	if err != nil {
		return AccessLevelInvalid, appstatus.BadRequest(err)
	}

	return DetermineAccessLevel(ctx, ids, unrestricted, restricted)
}

// VerifyInvocation checks if the caller has the specified permissions on the
// realm that the invocation with the specified id belongs to.
// There must not already be a transaction in the given context.
func VerifyInvocation(ctx context.Context, id invocations.ID, permissions ...realms.Permission) error {
	return VerifyInvocations(ctx, invocations.NewIDSet(id), permissions...)
}

// VerifyInvocations is checks multiple invocations' realms for the specified
// permissions.
// There must not already be a transaction in the given context.
func VerifyInvocations(ctx context.Context, ids invocations.IDSet, permissions ...realms.Permission) (err error) {
	if len(ids) == 0 {
		return nil
	}
	ctx, ts := trace.StartSpan(ctx, "resultdb.permissions.VerifyInvocations")
	defer func() { ts.End(err) }()

	realms, err := invocations.ReadRealms(span.Single(ctx), ids)
	if err != nil {
		return err
	}

	return verifyRealms(ctx, realms, permissions...)
}

// VerifyInvocationsByName does the same as VerifyInvocations but accepts
// an invocation name instead of an invocations.ID.
// There must not already be a transaction in the given context.
func VerifyInvocationsByName(ctx context.Context, invNames []string, permissions ...realms.Permission) error {
	ids, err := invocations.ParseNames(invNames)
	if err != nil {
		return appstatus.BadRequest(err)
	}
	return VerifyInvocations(ctx, ids, permissions...)
}

// VerifyInvocationByName does the same as VerifyInvocation but accepts
// invocation names instead of an invocations.IDSet.
// There must not already be a transaction in the given context.
func VerifyInvocationByName(ctx context.Context, invName string, permissions ...realms.Permission) error {
	return VerifyInvocationsByName(ctx, []string{invName}, permissions...)
}

func verifyRealms(ctx context.Context, realms map[invocations.ID]string, permissions ...realms.Permission) error {
	checked := stringset.New(1)
	for id, realm := range realms {
		if !checked.Add(realm) {
			continue
		}
		// Note: HasPermission does not make RPCs.
		for _, permission := range permissions {
			switch allowed, err := auth.HasPermission(ctx, permission, realm, nil); {
			case err != nil:
				return err
			case !allowed:
				return appstatus.Errorf(codes.PermissionDenied, `caller does not have permission %s in realm of invocation %s`, permission, id)
			}
		}
	}
	return nil
}
