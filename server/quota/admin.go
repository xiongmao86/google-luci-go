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
	"context"
	"text/template"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/runtime/protoiface"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"

	pb "go.chromium.org/luci/server/quota/proto"
)

// getEntry is a *template.Template for a Lua script which gets the given quota
// entry from Redis. Should be used after a single updateEntry.
//
// Template variables:
// Var: Name of a Lua variable holding the quota entry in memory.
var getEntry = template.Must(template.New("getEntry").Parse(`
	return {{.Var}}["resources"]
`))

// Ensure quotaAdmin implements QuotaAdminServer at compile-time.
var _ pb.QuotaAdminServer = &quotaAdmin{}

// quotaAdmin implements pb.QuotaAdminServer.
type quotaAdmin struct {
}

// Get returns the available resources for the given policy.
func (*quotaAdmin) Get(ctx context.Context, req *pb.GetRequest) (*pb.QuotaEntry, error) {
	// TODO: reimplement me.
	return nil, nil
}

// Set updates the available resources for the given policy.
func (*quotaAdmin) Set(ctx context.Context, req *pb.SetRequest) (*pb.QuotaEntry, error) {
	// TODO: reimplement me.
	return nil, nil
}

// NewQuotaAdminServer returns a pb.QuotaAdminServer with ACLs limited to the
// given groups. Readers have access to Get.
// TODO(crbug/1280055): Add more admin methods, detail access here.
func NewQuotaAdminServer(readerGroup, writerGroup string) pb.QuotaAdminServer {
	writers := []string{writerGroup}
	readers := append(writers, readerGroup)
	return &pb.DecoratedQuotaAdmin{
		// Prelude restricts access to the given groups.
		Prelude: func(ctx context.Context, methodName string, _ protoiface.MessageV1) (context.Context, error) {
			groups := writers
			if methodName == "Get" {
				groups = readers
			}
			switch is, err := auth.IsMember(ctx, groups...); {
			case err != nil:
				return ctx, errors.Annotate(err, "auth.IsMember").Err()
			case is:
				logging.Debugf(ctx, "%s called %q", auth.CurrentIdentity(ctx), methodName)
				return ctx, nil
			default:
				return ctx, appstatus.Errorf(codes.PermissionDenied, "unauthorized user %s", auth.CurrentIdentity(ctx))
			}
		},

		Service: &quotaAdmin{},

		// Postlude logs non-GRPC errors, and returns them as gRPC internal errors.
		Postlude: func(ctx context.Context, _ string, _ protoiface.MessageV1, err error) error {
			return appstatus.GRPCifyAndLog(ctx, err)
		},
	}
}
