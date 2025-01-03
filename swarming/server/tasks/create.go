// Copyright 2024 The LUCI Authors.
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
	"time"

	"github.com/google/uuid"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth/realms"

	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/resultdb"
)

// TaskRequestKeyGenerator defines a function to generate TaskRequest keys.
type TaskRequestKeyGenerator func(ctx context.Context) (*datastore.Key, error)

// Creation contains information to create a new task.
type Creation struct {
	// RequestID is used to make new task request idempotent.
	RequestID string

	// Request is the TaskRequest entity representing the new task.
	Request *model.TaskRequest

	// SecretBytes is the SecretBytes entity.
	SecretBytes *model.SecretBytes

	// ServerVersion is the version of the executing binary.
	ServerVersion string

	// NewTaskRequestKey is the function to generate Request's Key.
	//
	// Usually it's model.TaskRequestKey.
	NewTaskRequestKey TaskRequestKeyGenerator

	// ResultDBClientFactory can create a client to interact with ResultDB Recorder.
	ResultDBClientFactory resultdb.RecorderFactory

	// ResultDBHost is the hostname of ResultDB service.
	ResultDBHost string
}

// Run creates and stores all the entities to create a new task.
//
// The number of entities created is ~4: TaskRequest, TaskToRunShard and
// TaskResultSummary and (optionally) SecretBytes. They are in single entity
// group and saved in a single transaction.
// TODO(b/355013510): handle BuildTask.
func (c *Creation) Run(ctx context.Context) (*model.TaskResultSummary, error) {
	trs, err := c.dedupByRequestID(ctx)
	if err != nil {
		return nil, err
	}
	if trs != nil {
		return trs, nil
	}

	c.Request.Key, err = c.NewTaskRequestKey(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "error generating task request key").Err()
	}

	c.Request.TxnUUID = uuid.New().String()
	trs = model.NewTaskResultSummary(ctx, c.Request, c.ServerVersion)
	now := clock.Now(ctx)
	trs.Modified = now
	if c.SecretBytes != nil {
		c.SecretBytes.Key = model.SecretBytesKey(ctx, c.Request.Key)
	}

	// TODO(b/355013435): Dedup by properties hash.
	// TODO(b/355013251): Create TaskToRun.
	taskRunID := model.RequestKeyToTaskID(c.Request.Key, model.AsRunResult)
	rdbUpdateToken, err := c.createResultDBInvocation(ctx, taskRunID)
	if err != nil {
		return nil, errors.Annotate(err, "error creating ResultDB invocation").Err()
	}
	if rdbUpdateToken != "" {
		c.Request.ResultDBUpdateToken = rdbUpdateToken
		trs.ResultDBInfo = model.ResultDBInfo{
			Hostname:   c.ResultDBHost,
			Invocation: resultdb.InvocationName(ctx, taskRunID),
		}
	}

	err = datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		// Recheck TaskRequestID in transaction in case it has just been
		// created after previous check.
		dupTrs, err := c.dedupByRequestID(ctx)
		if err != nil {
			return err
		}
		if dupTrs != nil {
			trs = dupTrs
			return nil
		}

		//	Check ID collision.
		currentTaskID := model.RequestKeyToTaskID(c.Request.Key, model.AsRequest)
		existing := &model.TaskRequest{
			Key: c.Request.Key,
		}
		switch err = datastore.Get(ctx, existing); {
		case err == nil:
			if existing.TxnUUID == c.Request.TxnUUID {
				// Entities have been saved, nothing left to do.
				return nil
			}
			// ID collision encountered, should be rare.
			return errors.New("task already exists")
		case !errors.Is(err, datastore.ErrNoSuchEntity):
			return err
		}

		toPut := []any{
			c.Request,
			trs,
		}
		if c.SecretBytes != nil {
			toPut = append(toPut, c.SecretBytes)
		}

		// c.RequestID is being used the first time, create a new
		// TaskRequestID entity for it.
		if c.RequestID != "" {
			tri := &model.TaskRequestID{
				Key:      model.TaskRequestIDKey(ctx, c.RequestID),
				TaskID:   currentTaskID,
				ExpireAt: now.Add(time.Hour * 24 * 7),
			}
			toPut = append(toPut, tri)
		}

		// TODO(b/355013251): submit to RBE
		// TODO(b/355013510): handle BuildTask
		// TODO(b/355012874): Pubsub notification

		return datastore.Put(ctx, toPut...)
	}, nil)
	if err != nil {
		return nil, errors.Annotate(err, "error saving the task").Err()
	}

	// TODO(b/355013251): report metrics
	return trs, nil
}

func (c *Creation) dedupByRequestID(ctx context.Context) (*model.TaskResultSummary, error) {
	if c.RequestID == "" {
		return nil, nil
	}
	tri := &model.TaskRequestID{
		Key: model.TaskRequestIDKey(ctx, c.RequestID),
	}
	switch err := datastore.Get(ctx, tri); {
	case err == nil:
		trs, subErr := model.TaskResultSummaryFromID(ctx, tri.TaskID)
		if subErr != nil {
			return nil, errors.Annotate(subErr, "failed to get TaskResultSummary for request id %s", c.RequestID).Err()
		}
		return trs, nil
	case !errors.Is(err, datastore.ErrNoSuchEntity):
		return nil, errors.Annotate(err, "failed to get TaskRequestID for request id %s", c.RequestID).Err()
	default:
		return nil, nil
	}
}

func (c *Creation) createResultDBInvocation(ctx context.Context, taskRunID string) (string, error) {
	if !c.Request.ResultDB.Enable {
		return "", nil
	}
	realm := c.Request.Realm
	project, _ := realms.Split(realm)
	recorder, err := c.ResultDBClientFactory.MakeClient(ctx, c.ResultDBHost, project)
	if err != nil {
		return "", err
	}
	updateToken, err := recorder.CreateInvocation(
		ctx, taskRunID, realm, c.Request.ExecutionDeadline())
	if err != nil {
		return "", err
	}
	return updateToken, nil
}
