package buildbucket

import (
	"context"
	"net/http"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/cv/internal/tryjob"
)

type Updater struct{}

func (u *Updater) Kind() string {
	return "buildbucket"
}

func (u *Updater) Update(ctx context.Context, saved *tryjob.Tryjob) (tryjob.Status, *tryjob.Result, error) {
	// Ask buildbucket for the statu
	host, buildID, err := saved.ExternalID.ParseBuildbucketID()
	if err != nil {
		return 0, nil, err
	}
	bbClient, err := newClient(ctx, host)
	if err != nil {
		return 0, nil, err
	}
	// What mask do we need to use here?
	build, err := bbClient.GetBuild(ctx, &bbpb.GetBuildRequest{Id: buildID})
	if err != nil {
		return 0, nil, err
	}
	return toTryjobStatusAndResult(ctx, build)
}

func toTryjobStatusAndResult(ctx context.Context, b *bbpb.Build) (s tryjob.Status, r *tryjob.Result, err error) {
	s = tryjob.Status_STATUS_UNSPECIFIED
	r = &tryjob.Result{
		CreateTime: b.CreateTime,
		UpdateTime: timestamppb.New(clock.Now(ctx)),
		Backend: &tryjob.Result_Buildbucket_{
			Buildbucket: &tryjob.Result_Buildbucket{
				Id:     b.Id,
				Status: b.Status,
			},
		},
		// How do we read output from the build?
		//	Output: &recipe.Output{},
	}
	switch b.Status {
	case bbpb.Status_FAILURE:
		s = tryjob.Status_ENDED
		r.Status = tryjob.Result_FAILED_PERMANENTLY
	case bbpb.Status_INFRA_FAILURE:
		s = tryjob.Status_ENDED
		// Is this correct?
		r.Status = tryjob.Result_FAILED_TRANSIENTLY
	case bbpb.Status_CANCELED:
		s = tryjob.Status_CANCELLED
	case bbpb.Status_SUCCESS:
		s = tryjob.Status_ENDED
		r.Status = tryjob.Result_SUCCEEDED
	case bbpb.Status_STARTED, bbpb.Status_SCHEDULED:
		s = tryjob.Status_TRIGGERED
		// Is this correct?
		r.Status = tryjob.Result_UNKNOWN
	default:
		err = errors.Reason("unexpected buildbucket status %q", b.Status.String()).Tag(transient.Tag).Err()
	}
	return
}

func newClient(ctx context.Context, host string) (bbpb.BuildsClient, error) {
	rt, err := auth.GetRPCTransport(ctx, auth.AsProject)
	if err != nil {
		return nil, err
	}
	return bbpb.NewBuildsPRPCClient(&prpc.Client{
		C:    &http.Client{Transport: rt},
		Host: host,
	}), nil
}
