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

package rpc

import (
	"context"
	"fmt"
	"strings"
	"time"

	cipdCommon "go.chromium.org/luci/cipd/common"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	//"go.chromium.org/luci/common/sync/parallel"
	//"go.chromium.org/luci/gae/service/datastore"
	//"go.chromium.org/luci/gae/service/info"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/realms"
	"google.golang.org/grpc/codes"
	//"google.golang.org/protobuf/types/known/timestamppb"

	//"go.chromium.org/luci/buildbucket/appengine/internal/buildid"
	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	//"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
	//"go.chromium.org/luci/buildbucket/appengine/internal/resultdb"
	//"go.chromium.org/luci/buildbucket/appengine/internal/search"
	"go.chromium.org/luci/buildbucket/appengine/model"
	//"go.chromium.org/luci/buildbucket/appengine/tasks"
	//taskdefs "go.chromium.org/luci/buildbucket/appengine/tasks/defs"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/buildbucket/protoutil"
)

var permCreateBuild = realms.RegisterPermission("buildbucket.builds.create")

func unspecified() error {
	return errors.Reason("unspecified").Err()
}

func verifyCreateBuildRequestPermissions(ctx context.Context, req *pb.CreateBuildRequest) error {
	realm := fmt.Sprintf("%s:%s", req.Build.Builder.Project, req.Build.Builder.Bucket)
	switch allowed, err := auth.HasPermission(ctx, permCreateBuild, realm, nil); {
	case err != nil:
		return err
	case !allowed:
		return appstatus.Errorf(codes.PermissionDenied, `creator does not have permission to create build in realm %q`, realm)
	default:
		return nil
	}
}

func validateHostName(host string) error {
	switch {
	case host == "":
		return unspecified()
	case strings.Contains(host, "://"):
		return errors.Reason("must not contain '://'").Err()
	default:
		return nil
	}
}

func validateInfraBuildbucket(ib *pb.BuildInfra_Buildbucket) error {
	var err error
	switch {
	case ib == nil:
		return unspecified()
	case teeErr(validateRequestedDimensions(ib.RequestedDimensions), &err) != nil:
		return errors.Annotate(err, "requested_dimensions").Err()
	default:
		return nil
	}
}

func validateCaches(caches []*pb.BuildInfra_Swarming_CacheEntry) error {
	names := stringset.New(len(caches))
	pathes := stringset.New(len(caches))
	for i, cache := range caches {
		switch {
		case cache.Name == "":
			return errors.Reason(fmt.Sprintf("%dth cache: name unspecified", i)).Err()
		case len(cache.Name) > 128:
			return errors.Reason(fmt.Sprintf("%dth cache: name too long (limit is 128)", i)).Err()
		case !names.Add(cache.Name):
			return errors.Reason(fmt.Sprintf("duplicated cache name: %s", cache.Name)).Err()
		case cache.Path == "":
			return errors.Reason(fmt.Sprintf("%dth cache: path unspecified", i)).Err()
		case strings.Contains(cache.Path, "\\"):
			return errors.Reason(fmt.Sprintf("%dth cache: path must use POSIX format", i)).Err()
		case !pathes.Add(cache.Path):
			return errors.Reason(fmt.Sprintf("duplicated cache path: %s", cache.Path)).Err()
		case cache.WaitForWarmCache.AsDuration()%(60*time.Second) != 0:
			return errors.Reason(fmt.Sprintf("%dth cache: wait_for_warm_cache must be multiples of 60 seconds.", i)).Err()
		}
	}
	return nil
}

// validateDimension validates the requested dimension.
func validateDimension(dim *pb.RequestedDimension) error {
	var err error
	switch {
	case teeErr(validateExpirationDuration(dim.GetExpiration()), &err) != nil:
		return errors.Annotate(err, "expiration").Err()
	case dim.GetKey() == "":
		return errors.Reason("key must be specified").Err()
	case dim.Value == "":
		return errors.Reason("value must be specified").Err()
	default:
		return nil
	}
}

// validateDimensions validates the requested dimensions.
func validateDimensions(dims []*pb.RequestedDimension) error {
	for i, dim := range dims {
		if err := validateDimension(dim); err != nil {
			return errors.Annotate(err, "[%d]", i).Err()
		}
	}
	return nil
}

func validateInfraSwarming(is *pb.BuildInfra_Swarming) error {
	var err error
	switch {
	case is == nil:
		return unspecified()
	case teeErr(validateHostName(is.GetHostname()), &err) != nil:
		return errors.Annotate(err, "hostname").Err()
	case is.Priority < 0 || is.Priority > 255:
		return errors.Reason("priority must be in [0, 255]").Err()
	case teeErr(validateDimensions(is.TaskDimensions), &err) != nil:
		return errors.Annotate(err, "task_dimensions").Err()
	case teeErr(validateCaches(is.GetCaches()), &err) != nil:
		return errors.Annotate(err, "task_dimensions").Err()
	default:
		return nil
	}
}

func validateInfraLogDog(il *pb.BuildInfra_LogDog) error {
	var err error
	switch {
	case il == nil:
		return unspecified()
	case teeErr(validateHostName(il.GetHostname()), &err) != nil:
		return errors.Annotate(err, "hostname").Err()
	default:
		return nil
	}
}

func validateInfraRecipe(ir *pb.BuildInfra_Recipe) error {
	var err error
	switch {
	case ir == nil:
		return nil
	case teeErr(cipdCommon.ValidatePackageName(ir.CipdPackage), &err) != nil:
		return errors.Annotate(err, "cipd_package").Err()
	default:
		return nil
	}
}

func validateInfraBBAgent(iba *pb.BuildInfra_BBAgent) error {
	var err error
	switch {
	case iba == nil:
		return unspecified()
	case iba.GetPayloadPath() == "":
		return errors.Annotate(unspecified(), "payload_path").Err()
	case iba.GetCacheDir() == "":
		return errors.Annotate(unspecified(), "cache_dir").Err()
	case iba.GetInput() != nil:
		return errors.Reason("build.infra.bbagent.input is deprecated, use build.Infra.Buildbucket.Agent.Input instead").Err()
	}
	for _, host := range iba.GetKnownPublicGerritHosts() {
		if err = validateHostName(host); err != nil {
			return errors.Annotate(err, "known_public_gerrit_hosts").Err()
		}
	}
	return nil
}

func validateInfraResultDB(irdb *pb.BuildInfra_ResultDB) error {
	var err error
	switch {
	case irdb == nil:
		return nil
	case teeErr(validateHostName(irdb.GetHostname()), &err) != nil:
		return errors.Annotate(err, "hostname").Err()
	default:
		return nil
	}
}

func validateInfra(infra *pb.BuildInfra) error {
	var err error
	switch {
	case infra == nil:
		return unspecified()
	case teeErr(validateInfraBuildbucket(infra.GetBuildbucket()), &err) != nil:
		return errors.Annotate(err, "buildbucket").Err()
	case teeErr(validateInfraSwarming(infra.GetSwarming()), &err) != nil:
		return errors.Annotate(err, "swarming").Err()
	case teeErr(validateInfraLogDog(infra.GetLogdog()), &err) != nil:
		return errors.Annotate(err, "logdog").Err()
	case teeErr(validateInfraRecipe(infra.GetRecipe()), &err) != nil:
		return errors.Annotate(err, "recipe").Err()
	case teeErr(validateInfraBBAgent(infra.GetBbagent()), &err) != nil:
		return errors.Annotate(err, "bbagent").Err()
	case teeErr(validateInfraResultDB(infra.GetResultdb()), &err) != nil:
		return errors.Annotate(err, "resultdb").Err()
	case infra.GetBackend() != nil:
		return errors.Reason("backend: should not be specified").Err()
	default:
		return nil
	}
}

func validateInput(wellKnownExperiments stringset.Set, in *pb.Build_Input) error {
	var err error
	switch {
	case in == nil:
		return unspecified()
	case teeErr(validateGerritChanges(in.GerritChanges), &err) != nil:
		return errors.Annotate(err, "gerrit_changes").Err()
	case in.GitilesCommit != nil && teeErr(validateCommitWithRef(in.GitilesCommit), &err) != nil:
		return errors.Annotate(err, "gitiles_commit").Err()
	case in.Properties != nil && teeErr(validateProperties(in.Properties), &err) != nil:
		return errors.Annotate(err, "properties").Err()
	}
	for _, expName := range in.Experiments {
		if err := config.ValidateExperimentName(expName, wellKnownExperiments); err != nil {
			return errors.Annotate(err, "experiment %q", expName).Err()
		}
	}
	return nil
}

func validateBuild(wellKnownExperiments stringset.Set, b *pb.Build, parent *model.Build) error {
	var err error
	switch {
	case b == nil:
		return unspecified()
	case b.GetBuilder() == nil:
		return errors.Reason("builder is required").Err()
	case teeErr(protoutil.ValidateRequiredBuilderID(b.Builder), &err) != nil:
		return errors.Annotate(err, "builder").Err()
	case teeErr(validateExecutable(b.Exe), &err) != nil:
		return errors.Annotate(err, "exe").Err()
	case teeErr(validateInput(wellKnownExperiments, b.Input), &err) != nil:
		return errors.Annotate(err, "input").Err()
	case teeErr(validateInfra(b.Infra), &err) != nil:
		return errors.Annotate(err, "infra").Err()
	case teeErr(validateTags(b.Tags, TagNew), &err) != nil:
		return errors.Annotate(err, "tags").Err()
	case parent == nil && b.CanOutliveParent:
		return errors.Reason("can_outlive_parent is set without parent build token").Err()
	default:
		return nil
	}
}

func validateCreateBuildRequest(wellKnownExperiments stringset.Set, req *pb.CreateBuildRequest, parent *model.Build) (*model.BuildMask, error) {
	if err := validateBuild(wellKnownExperiments, req.GetBuild(), parent); err != nil {
		return nil, errors.Annotate(err, "build").Err()
	}

	if strings.Contains(req.GetRequestId(), "/") {
		return nil, errors.Reason("request_id cannot contain '/'").Err()
	}

	m, err := model.NewBuildMask("", nil, req.Mask)
	if err != nil {
		return nil, errors.Annotate(err, "invalid mask").Err()
	}

	return m, nil
}

// CreateBuild handles a request to schedule a build. Implements pb.BuildsServer.
func (*Builds) CreateBuild(ctx context.Context, req *pb.CreateBuildRequest) (*pb.Build, error) {
	if err := verifyCreateBuildRequestPermissions(ctx, req); err != nil {
		return nil, err
	}

	globalCfg, err := config.GetSettingsCfg(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "error fetching service config").Err()
	}
	wellKnownExperiments := protoutil.WellKnownExperiments(globalCfg)

	pBld, err := validateParent(ctx)
	if err != nil {
		return nil, err
	}

	_, err = validateCreateBuildRequest(wellKnownExperiments, req, pBld)
	if err != nil {
		return nil, appstatus.BadRequest(err)
	}

	return nil, errors.New("not implemented")
}
