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
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/realms"
	"google.golang.org/grpc/codes"

	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/buildbucket/protoutil"
)

var permCreateBuild = realms.RegisterPermission("buildbucket.builds.create")

func unspecifiedErr() error {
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
		return unspecifiedErr()
	case strings.Contains(host, "://"):
		return errors.Reason("must not contain '://'").Err()
	default:
		return nil
	}
}

func validateAgentInput(in *pb.BuildInfra_Buildbucket_Agent_Input) error {
	if in == nil {
		return unspecifiedErr()
	}

	for path, ref := range in.GetData() {
		for i, spec := range ref.GetCipd().GetSpecs() {
			if err := cipdCommon.ValidatePackageName(spec.GetPackage()); err != nil {
				return errors.Annotate(err, "[%s]: [%d]: cipd.package", path, i).Err()
			}
			if err := cipdCommon.ValidateInstanceVersion(spec.GetVersion()); err != nil {
				return errors.Annotate(err, "[%s]: [%d]: cipd.version", path, i).Err()
			}
		}
	}
	return nil
}

func validateAgentSource(src *pb.BuildInfra_Buildbucket_Agent_Source) error {
	if src == nil {
		return unspecifiedErr()
	}

	cipd := src.GetCipd()
	if !strings.HasSuffix(cipd.GetPackage(), "/${platform}") {
		return errors.Reason("cipd.package: must end with '/${platform}'").Err()
	}
	if err := cipdCommon.ValidateInstanceVersion(cipd.GetVersion()); err != nil {
		return errors.Annotate(err, "cipd.version").Err()
	}
	return nil
}

func validateAgentPurposes(purposes map[string]pb.BuildInfra_Buildbucket_Agent_Purpose, in *pb.BuildInfra_Buildbucket_Agent_Input) error {
	if len(purposes) == 0 {
		return nil
	}

	for path := range purposes {
		if _, ok := in.GetData()[path]; !ok {
			return errors.Reason("Invalid path %s - not in input dataRef", path).Err()
		}
	}
	return nil
}

func validateAgent(agent *pb.BuildInfra_Buildbucket_Agent) error {
	var err error
	switch {
	case agent == nil:
		return unspecifiedErr()
	case agent.GetOutput() != nil:
		return errors.Reason("output: should not be specified").Err()
	case teeErr(validateAgentInput(agent.GetInput()), &err) != nil:
		return errors.Annotate(err, "input").Err()
	case teeErr(validateAgentSource(agent.GetSource()), &err) != nil:
		return errors.Annotate(err, "source").Err()
	case teeErr(validateAgentPurposes(agent.GetPurposes(), agent.GetInput()), &err) != nil:
		return errors.Annotate(err, "purposes").Err()
	default:
		return nil
	}
}

func validateInfraBuildbucket(ib *pb.BuildInfra_Buildbucket) error {
	var err error
	switch {
	case ib == nil:
		return unspecifiedErr()
	case teeErr(validateAgent(ib.GetAgent()), &err) != nil:
		return errors.Annotate(err, "agent").Err()
	}
	for _, host := range ib.GetKnownPublicGerritHosts() {
		if err = validateHostName(host); err != nil {
			return errors.Annotate(err, "known_public_gerrit_hosts").Err()
		}
	}
	return nil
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

func validateInfraSwarming(is *pb.BuildInfra_Swarming) error {
	var err error
	switch {
	case is == nil:
		return unspecifiedErr()
	case teeErr(validateHostName(is.GetHostname()), &err) != nil:
		return errors.Annotate(err, "hostname").Err()
	case is.GetPriority() < 0 || is.GetPriority() > 255:
		return errors.Reason("priority must be in [0, 255]").Err()
	case teeErr(validateRequestedDimensions(is.GetTaskDimensions()), &err) != nil:
		return errors.Annotate(err, "task_dimensions").Err()
	case teeErr(validateCaches(is.GetCaches()), &err) != nil:
		return errors.Annotate(err, "caches").Err()
	default:
		return nil
	}
}

func validateInfraLogDog(il *pb.BuildInfra_LogDog) error {
	var err error
	switch {
	case il == nil:
		return unspecifiedErr()
	case teeErr(validateHostName(il.GetHostname()), &err) != nil:
		return errors.Annotate(err, "hostname").Err()
	default:
		return nil
	}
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
		return unspecifiedErr()
	case teeErr(validateInfraBuildbucket(infra.GetBuildbucket()), &err) != nil:
		return errors.Annotate(err, "buildbucket").Err()
	case teeErr(validateInfraSwarming(infra.GetSwarming()), &err) != nil:
		return errors.Annotate(err, "swarming").Err()
	case teeErr(validateInfraLogDog(infra.GetLogdog()), &err) != nil:
		return errors.Annotate(err, "logdog").Err()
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
		return unspecifiedErr()
	case teeErr(validateGerritChanges(in.GerritChanges), &err) != nil:
		return errors.Annotate(err, "gerrit_changes").Err()
	case in.GetGitilesCommit() != nil && teeErr(validateCommitWithRef(in.GitilesCommit), &err) != nil:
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

func validateExe(exe *pb.Executable) error {
	var err error
	switch {
	case exe == nil:
		return nil
	case exe.GetCipdPackage() != "" && teeErr(cipdCommon.ValidatePackageName(exe.CipdPackage), &err) != nil:
		return errors.Annotate(err, "cipd_package").Err()
	case exe.GetCipdVersion() != "" && teeErr(cipdCommon.ValidateInstanceVersion(exe.CipdVersion), &err) != nil:
		return errors.Annotate(err, "cipd_version").Err()
	default:
		return nil
	}
}

func validateBuild(wellKnownExperiments stringset.Set, b *pb.Build) error {
	var err error
	switch {
	case b == nil:
		return unspecifiedErr()
	case b.GetBuilder() == nil:
		return errors.Reason("builder is required").Err()
	case b.GetStatus() != pb.Status_STATUS_UNSPECIFIED:
		return errors.Reason("status cannot be specified").Err()
	case b.GetSummaryMarkdown() != "":
		return errors.Reason("summary_markdown cannot be specified").Err()
	case b.GetStatusDetails() != nil:
		return errors.Reason("status_details cannot be specified").Err()
	case len(b.GetSteps()) > 0:
		return errors.Reason("steps cannot be specified").Err()
	case b.GetOutput() != nil:
		return errors.Reason("output cannot be specified").Err()
	case teeErr(protoutil.ValidateRequiredBuilderID(b.Builder), &err) != nil:
		return errors.Annotate(err, "builder").Err()
	case teeErr(validateExe(b.Exe), &err) != nil:
		return errors.Annotate(err, "exe").Err()
	case teeErr(validateInput(wellKnownExperiments, b.Input), &err) != nil:
		return errors.Annotate(err, "input").Err()
	case teeErr(validateInfra(b.Infra), &err) != nil:
		return errors.Annotate(err, "infra").Err()
	case teeErr(validateTags(b.Tags, TagNew), &err) != nil:
		return errors.Annotate(err, "tags").Err()
	default:
		return nil
	}
}

func validateCreateBuildRequest(wellKnownExperiments stringset.Set, req *pb.CreateBuildRequest) (*model.BuildMask, error) {
	if err := validateBuild(wellKnownExperiments, req.GetBuild()); err != nil {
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

func clearUpOutputOnly(b *pb.Build) {
	m := b.ProtoReflect()
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		opts := fd.Options().(*descriptorpb.FieldOptions)
		if proto.GetExtension(opts, policypb.E_NonSensitive).(bool) {
			return true
		}
		m.Clear(fd)
		return true
	})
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

	_, err = validateCreateBuildRequest(wellKnownExperiments, req)
	if err != nil {
		return nil, appstatus.BadRequest(err)
	}

	return nil, errors.New("not implemented")
}
