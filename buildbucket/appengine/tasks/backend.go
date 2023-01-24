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

package tasks

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"google.golang.org/api/googleapi"

	grpc "google.golang.org/grpc"
	emptypb "google.golang.org/protobuf/types/known/emptypb"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/tq"

	"go.chromium.org/luci/buildbucket/appengine/internal/config"
	"go.chromium.org/luci/buildbucket/appengine/internal/metrics"
	"go.chromium.org/luci/buildbucket/appengine/model"
	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/buildbucket/protoutil"
)

const (
	// runTaskGiveUpTimeout indicates how long to retry
	// the CreateBackendTask before giving up with INFRA_FAILURE.
	runTaskGiveUpTimeout = 10 * 60 * time.Second
)

type MockTaskBackendClientKey struct{}

type TaskBackendClient interface {
	RunTask(ctx context.Context, taskReq *pb.RunTaskRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	FetchTasks(ctx context.Context, taskReq *pb.FetchTasksRequest, opts ...grpc.CallOption) (*pb.FetchTasksResponse, error)
}

func newTaskBackendClient(ctx context.Context, host string, project string) (TaskBackendClient, error) {
	if mockClient, ok := ctx.Value(MockTaskBackendClientKey{}).(TaskBackendClient); ok {
		return mockClient, nil
	}

	t, err := auth.GetRPCTransport(ctx, auth.AsProject, auth.WithProject(project))
	if err != nil {
		return nil, err
	}

	return pb.NewTaskBackendPRPCClient(&prpc.Client{
		C:       &http.Client{Transport: t},
		Host:    host,
		Options: prpc.DefaultOptions(),
	}), nil
}

// BackendClient is the client to communicate with TaskBackend.
// It wraps a pb.TaskBackendClient.
type BackendClient struct {
	client TaskBackendClient
}

// NewBackendClient creates a client to communicate with Buildbucket.
func NewBackendClient(ctx context.Context, bld *pb.Build) (*BackendClient, error) {
	hostnname, err := computeHostnameFromTarget(ctx, bld.Infra.Backend.Task.Id.Target)
	if err != nil {
		return nil, tq.Fatal.Apply(err)
	}

	client, err := newTaskBackendClient(ctx, hostnname, bld.Builder.Project)
	if err != nil {
		return nil, err
	}

	return &BackendClient{
		client: client,
	}, nil
}

// RunTask returns for the requested task.
func (c *BackendClient) RunTask(ctx context.Context, taskReq *pb.RunTaskRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	return c.client.RunTask(ctx, taskReq)
}

// GetTaskResult calls `TaskBackend.FetchTasks` RPC to get the result of a task via a pb.taskID object.
func (c *BackendClient) GetTaskResult(ctx context.Context, taskID *pb.TaskID) (*pb.FetchTasksResponse, error) {
	subCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	request := &pb.FetchTasksRequest{TaskIds: []*pb.TaskID{taskID}}
	return c.client.FetchTasks(subCtx, request)
}

func computeHostnameFromTarget(ctx context.Context, target string) (hostname string, err error) {
	globalCfg, err := config.GetSettingsCfg(ctx)
	if err != nil {
		return "", errors.Annotate(err, "could not get global settings config").Err()
	}
	for _, config := range globalCfg.Backends {
		if config.Target == target {
			return config.Hostname, nil
		}
	}
	return "", errors.Reason("could not find target in global config settings").Err()
}

// RunTaskRequest related code
func computeRequestID(hostname string) uuid.UUID {
	// RequestId = current timestamp + GAE Hostname (which is random)
	timpestamp := time.Now().Unix()
	inputStr := strconv.FormatInt(timpestamp, 10) + hostname
	id := uuid.NewSHA1(uuid.Nil, []byte(inputStr))
	return id
}

func computeBackendNewTaskReq(ctx context.Context, build *model.Build, infra *model.BuildInfra) (*pb.RunTaskRequest, error) {
	backend := infra.Proto.GetBackend()
	if backend == nil {
		return nil, errors.New("infra.Proto.Backend isn't set")
	}

	reqID := computeRequestID(infra.Proto.Buildbucket.Hostname)

	taskReq := &pb.RunTaskRequest{
		Target:        backend.Task.Id.Target,
		RequestId:     reqID.String(),
		BuildId:       strconv.FormatInt(build.Proto.Id, 10),
		Realm:         build.Realm(),
		BackendConfig: backend.Config,
	}
	return taskReq, nil
}

// SyncBuildWithBackend synchronizes the build with the provided backend.
// If the backend task does not exist yet, creates it.
// Otherwise, updates the build state to match backend task state.
//
// Cloud tasks handler will retry the task if any error is thrown, unless it's
// tagged with tq.Fatal.
func SyncBuildWithBackend(ctx context.Context, buildID int64, generation int64) error {
	bld := &model.Build{ID: buildID}
	infra := &model.BuildInfra{Build: datastore.KeyForObj(ctx, bld)}
	switch err := datastore.Get(ctx, bld, infra); {
	case errors.Contains(err, datastore.ErrNoSuchEntity):
		return tq.Fatal.Apply(errors.Annotate(err, "build %d or buildInfra not found", buildID).Err())
	case err != nil:
		return transient.Tag.Apply(errors.Annotate(err, "failed to fetch build %d or buildInfra", buildID).Err())
	}
	if protoutil.IsEnded(bld.Status) {
		logging.Infof(ctx, "build %d is ended", buildID)
		return nil
	}
	if clock.Now(ctx).Sub(bld.CreateTime) > model.BuildMaxCompletionTime {
		fmt.Println("here_clock_error")
		logging.Infof(ctx, "build %d (create_time:%s) has passed the sync deadline: %s", buildID, bld.CreateTime, model.BuildMaxCompletionTime)
		return nil
	}
	bld.Proto.Infra = infra.Proto

	// Create a backend task client
	backend, err := NewBackendClient(ctx, bld.Proto)
	if err != nil {
		return tq.Fatal.Apply(errors.Annotate(err, "failed to connect to backend service").Err())
	}
	if bld.Proto.Infra.Backend.Task.Id.GetId() == "" {
		if err := createBackendTask(ctx, bld.ID, backend); err != nil {
			// Mark build as Infra_failure for fatal and non-retryable errors.
			if tq.Fatal.In(err) {
				return failBuild(ctx, bld.ID, err.Error())
			}

			return err
		}
	} else {
		if err := syncBuildWithBackendTaskResult(ctx, bld.ID, bld.Proto.Infra.Backend.Task.Id, backend); err != nil {
			// Tq should retry non-fatal errors.
			if !tq.Fatal.In(err) {
				return err
			}
			// For fatal errors, we just log it and continue to the part of enqueueing
			// the next generation sync task.
			logging.Errorf(ctx, "Dropping the sync task due to the fatal error: %s", err)
		}
	}
	return nil
}

// syncBuildWithBackendTaskResult syncs Build entity in the datastore with a result of the backend task.
func syncBuildWithBackendTaskResult(ctx context.Context, buildID int64, taskID *pb.TaskID, backend *BackendClient) error {
	taskResult, err := backend.GetTaskResult(ctx, taskID)
	if err != nil {
		logging.Errorf(ctx, "failed to fetch backend task %s for build %d: %s", taskID, buildID, err)
		if apiErr, ok := err.(*googleapi.Error); ok && apiErr.Code >= 400 && apiErr.Code < 500 {
			return failBuild(ctx, buildID, fmt.Sprintf("invalid swarming task %s", taskID))
		}
		return transient.Tag.Apply(err)
	}
	if taskResult == nil {
		return failBuild(ctx, buildID, fmt.Sprintf("Backend task %s unexpectedly disappeared", taskID))
	}
	var statusChanged bool
	bld := &model.Build{
		ID: buildID,
	}
	err = datastore.RunInTransaction(ctx, func(ctx context.Context) (err error) {
		infra := &model.BuildInfra{Build: datastore.KeyForObj(ctx, bld)}
		if err := datastore.Get(ctx, bld, infra); err != nil {
			return transient.Tag.Apply(errors.Annotate(err, "failed to fetch build or buildInfra: %d", bld.ID).Err())
		}
		// For now we will just update based on changes in task status
		oldStatus := bld.Status
		newStatus := taskResult.Tasks[0].Status
		statusChanged = oldStatus != newStatus
		if !statusChanged {
			return nil
		}
		// Setting new status
		now := clock.Now(ctx)
		protoutil.SetStatus(now, bld.Proto, newStatus)
		bld.Status = newStatus
		infra.Proto.Backend.Task.Status = newStatus

		toPut := []interface{}{bld, infra}
		switch {
		case statusChanged && bld.Proto.Status == pb.Status_STARTED:
			if err := NotifyPubSub(ctx, bld); err != nil {
				return transient.Tag.Apply(err)
			}
		case statusChanged && protoutil.IsEnded(bld.Proto.Status):
			steps := &model.BuildSteps{Build: datastore.KeyForObj(ctx, bld)}
			// If the build has no steps, CancelIncomplete will return false.
			if err := model.GetIgnoreMissing(ctx, steps); err != nil {
				return transient.Tag.Apply(errors.Annotate(err, "failed to fetch steps for build %d", bld.ID).Err())
			}
			switch changed, err := steps.CancelIncomplete(ctx, bld.Proto.EndTime); {
			case err != nil:
				// The steps are fetched from datastore and should always be valid in
				// CancelIncomplete. But in case of any errors, we can just log it here
				// instead of rethrowing it to make the entire flow fail or retry.
				logging.Errorf(ctx, "failed to mark steps cancelled for build %d: %s", bld.ID, err)
			case changed:
				toPut = append(toPut, steps)
			}
			if err := sendOnBuildCompletion(ctx, bld); err != nil {
				return transient.Tag.Apply(err)
			}
		}
		return transient.Tag.Apply(datastore.Put(ctx, toPut...))
	}, nil)

	switch {
	case err != nil:
	case !statusChanged:
	case bld.Status == pb.Status_STARTED:
		metrics.BuildStarted(ctx, bld)
	case protoutil.IsEnded(bld.Status):
		metrics.BuildCompleted(ctx, bld)
	}
	return err
}

// createBackendTask creates a backend task for the build.
func createBackendTask(ctx context.Context, buildID int64, backend *BackendClient) error {
	bld := &model.Build{ID: buildID}
	infra := &model.BuildInfra{Build: datastore.KeyForObj(ctx, bld)}
	switch err := datastore.Get(ctx, bld, infra); {
	case errors.Contains(err, datastore.ErrNoSuchEntity):
		return tq.Fatal.Apply(errors.Annotate(err, "build %d or buildInfra not found", buildID).Err())
	case err != nil:
		return transient.Tag.Apply(errors.Annotate(err, "failed to fetch build %d or buildInfra", buildID).Err())
	}

	taskReq, err := computeBackendNewTaskReq(ctx, bld, infra)
	if err != nil {
		return tq.Fatal.Apply(err)
	}

	// Create a backend task via RunTask
	_, err = backend.RunTask(ctx, taskReq)
	if err != nil {
		// Give up if HTTP 500s are happening continuously. Otherwise re-throw the
		// error so Cloud Tasks retries the task.
		if apiErr, _ := err.(*googleapi.Error); apiErr == nil || apiErr.Code >= 500 {
			if clock.Now(ctx).Sub(bld.CreateTime) < runTaskGiveUpTimeout {
				return transient.Tag.Apply(errors.Annotate(err, "failed to create a backend task").Err())
			}
			logging.Errorf(ctx, "Give up backend task creation retry after %s", runTaskGiveUpTimeout.String())
		}
		logging.Errorf(ctx, "Backend task creation failure:%s. RunTask request: %+v", err, taskReq)
		return tq.Fatal.Apply(errors.Annotate(err, "failed to create a backend task").Err())
	}

	return nil
}
