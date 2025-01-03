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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/swarming/server/model"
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
	NewTaskRequestKey TaskRequestKeyGenerator
}

// Run creates and stores all the entities to create a new task.
//
// The number of entities created is ~4: TaskRequest, TaskToRunShard and
// TaskResultSummary and (optionally) SecretBytes. They are in single entity
// group and saved in a single transaction.
// TODO(b/355013510): handle BuildTask.
//
// Returns a grpc error if there's an issue.
func (c *Creation) Run(ctx context.Context) (*model.TaskResultSummary, error) {
	trs, err := c.dedupByRequestID(ctx)
	if err != nil {
		return nil, err
	}
	if trs != nil {
		return trs, nil
	}

	// Note: this key is not final. We may need to change it in the transaction
	// below if it is already occupied.
	c.Request.Key, err = c.NewTaskRequestKey(ctx)
	if err != nil {
		logging.Errorf(ctx, "Error generating task request key: %s", err)
		return nil, status.Errorf(codes.Internal, "error generating task request key")
	}
	trs = model.NewTaskResultSummary(ctx, c.Request, c.ServerVersion)
	now := clock.Now(ctx)
	trs.Modified = now

	// TODO(b/355013435): Dedup by properties hash.
	// TODO(b/355013250): Create ResultDB invocation.

	var trr *model.TaskRunResult
	reparent := func(reqKey *datastore.Key) {
		// Changes entity group key for all entities being stored.
		c.Request.Key = reqKey
		trs.Key = model.TaskResultSummaryKey(ctx, reqKey)
		if c.SecretBytes != nil {
			c.SecretBytes.Key = model.SecretBytesKey(ctx, reqKey)
		}
		if trr != nil {
			trr.Key = model.TaskRunResultKey(ctx, reqKey)
		}
	}
	// Populate all initial keys.
	reparent(c.Request.Key)
	c.Request.TxnUUID = uuid.New().String()

	attempt := 0
	duppedByReqID := false
	collisionErr := errors.New("task ID collided")
	for true {
		attempt++
		txnErr := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
			// Recheck TaskRequestID in transaction in case it has just been
			// created after previous check.
			dupTrs, err := c.dedupByRequestID(ctx)
			if err != nil {
				return err
			}
			if dupTrs != nil {
				duppedByReqID = true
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
				return collisionErr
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
			if trr != nil {
				toPut = append(toPut, trr)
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
		if txnErr == nil {
			break
		}
		if !errors.Is(txnErr, collisionErr) {
			// datastore error, retry.
			continue
		}

		// Reparent.
		newKey, err := c.NewTaskRequestKey(ctx)
		if err != nil {
			logging.Errorf(ctx, "Error generating task request key: %s", err)
			return nil, status.Errorf(codes.Internal, "error generating task request key")
		}
		logging.Warningf(
			ctx,
			"Task ID collision: %s already exists, using %s instead",
			model.RequestKeyToTaskID(c.Request.Key, model.AsRequest),
			model.RequestKeyToTaskID(newKey, model.AsRequest),
		)
		reparent(newKey)
	}
	if !duppedByReqID {
		logging.Debugf(ctx, "Committed txn on attempt %d", attempt)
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
			logging.Errorf(ctx, "Error fetching the task recorded for request ID %s: %s", c.RequestID, subErr)
			return nil, status.Errorf(codes.Internal, "datastore error fetching the task")
		}
		return trs, nil
	case !errors.Is(err, datastore.ErrNoSuchEntity):
		return nil, status.Errorf(codes.Internal, "datastore error fetching the task")
	default:
		return nil, nil
	}
}
