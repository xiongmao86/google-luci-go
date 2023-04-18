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

package testmetadataupdator

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/spanner"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/proto/mask"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/spanutil"
	"go.chromium.org/luci/resultdb/internal/tasks/taskspb"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/span"
	"go.chromium.org/luci/server/tq"
)

// TestMetadataTask describes how to route bq update test metadata task.
var TestMetadataTask = tq.RegisterTaskClass(tq.TaskClass{
	ID:            "update-test-metadata",
	Prototype:     &taskspb.UpdateTestMetadata{},
	Kind:          tq.Transactional,
	Queue:         "testmetadataupdator",
	RoutingPrefix: "/internal/tasks/testmetadataupdator",
})

var testResultFieldMask = mask.MustFromReadMask(&pb.TestResult{},
	"test_id",
	"test_metadata",
)

// Expiration time of a test metadata.
// After expiry, the test metadata will be updated by any newer test results.
var metadataExpiry = 48 * time.Hour

// / InitServer initializes a finalizer server.
func InitServer(srv *server.Server) {
	// init() below takes care of everything.
}

func init() {
	TestMetadataTask.AttachHandler(func(ctx context.Context, msg proto.Message) error {
		task := msg.(*taskspb.UpdateTestMetadata)
		return updateTestMetadata(ctx, invocations.ID(task.InvocationId))
	})
}

// updateTestMetadata update the TestMetadata table with test results in the given invocation
// and invocations that inherit its commit source information.
func updateTestMetadata(ctx context.Context, invID invocations.ID) error {
	inv, err := invocations.Read(span.Single(ctx), invID)
	if err != nil {
		return err
	}
	if inv.State != pb.Invocation_FINALIZED {
		return errors.Reason("Invocation is not finalized %s", invID).Err()
	}
	source := inv.SourceSpec.Sources
	if source == nil || inv.SourceSpec.Inherit {
		logging.Infof(ctx, "Not a root invocation %s", inv.Name)
		return nil
	}
	if len(source.Changelists) > 0 || source.IsDirty {
		logging.Infof(ctx, "Not a major CQ invocation %s", inv.Name)
		return nil
	}

	invIDs, err := findDescendants(ctx, invID)
	if err != nil {
		return errors.Annotate(err, "find descendatns invocation %s", invID).Err()
	}

	updator := newUpdator(source, invIDs)
	return updator.run(ctx)
}

// findDescendants finds and return all invocations (including the root)
// which inherit commit source information from the root.
func findDescendants(ctx context.Context, invID invocations.ID) (invocations.IDSet, error) {
	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	// Walk the graph of invocations, starting from the root, along the inclusion
	// edges.
	seen := make(invocations.IDSet, 1)
	var mu sync.Mutex

	// Limit the number of concurrent queries.
	sem := semaphore.NewWeighted(64)

	eg, ctx := errgroup.WithContext(ctx)
	defer eg.Wait()

	var visit func(id invocations.ID)
	visit = func(id invocations.ID) {
		// Do not visit same node twice.
		mu.Lock()
		if seen.Has(id) {
			mu.Unlock()
			return
		}
		seen.Add(id)
		mu.Unlock()

		// Concurrently fetch inclusions without a lock.
		eg.Go(func() error {
			// Limit concurrent Spanner queries.
			if err := sem.Acquire(ctx, 1); err != nil {
				return err
			}
			defer sem.Release(1)

			st := spanner.NewStatement(`
				SELECT included.InvocationId
				FROM IncludedInvocations incl
				JOIN Invocations included on incl.IncludedInvocationId = included.InvocationId
				WHERE incl.InvocationId = @invID AND included.InheritSources
			`)
			st.Params = spanutil.ToSpannerMap(map[string]any{"invID": id})
			var b spanutil.Buffer
			return span.Query(ctx, st).Do(func(row *spanner.Row) error {
				var includedID invocations.ID
				if err := b.FromSpanner(row, &includedID); err != nil {
					return err
				}
				visit(includedID)
				return nil
			})
		})
	}

	visit(invID)

	if err := eg.Wait(); err != nil {
		return nil, err
	}
	return seen, nil
}

// fieldExistenceBitField returns bit fields contains 0 or 1 in each bit to indicate
// the existence of each field in the test metadata.
// Fields from the lowest bit to highest bit:
// TestMetadata.name
// TestMetadata.location.repo
// TestMetadata.location.file_name
// TestMetadata.location.line
// TestMetadata.bug_component
func fieldExistenceBitField(metadata *pb.TestMetadata) uint8 {
	bitField := uint8(0)
	bitFieldOrder := []string{
		"name",
		"location.repo",
		"location.file_name",
		"location.line",
		"bug_component",
	}
	for i, k := range bitFieldOrder {
		if exist(strings.Split(k, "."), metadata.ProtoReflect()) {
			bitField += uint8(math.Pow(2, float64(i)))
		}
	}
	return bitField
}

func exist(fieldNameTokens []string, message protoreflect.Message) bool {
	if len(fieldNameTokens) == 0 {
		return true
	}
	curName := fieldNameTokens[0]
	fd := message.Descriptor().Fields().ByTextName(curName)
	if message.Has(fd) {
		if fd.Kind() == protoreflect.MessageKind {
			return exist(fieldNameTokens[1:], message.Get(fd).Message())
		}
		return len(fieldNameTokens) == 1
	}
	return false
}

// Schedule schedules tasks for all the finalized invocations.
func Schedule(ctx context.Context, invID invocations.ID) error {
	return tq.AddTask(ctx, &tq.Task{
		Title:   string(invID),
		Payload: &taskspb.UpdateTestMetadata{InvocationId: string(invID)},
	})
}
