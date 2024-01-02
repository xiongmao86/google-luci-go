// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bq

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"testing"
	"time"

	"cloud.google.com/go/bigquery/storage/apiv1/storagepb"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/logging/memlogger"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/tq"
	"go.chromium.org/luci/server/tq/tqtesting"

	bqpb "go.chromium.org/luci/swarming/proto/api"
	"go.chromium.org/luci/swarming/server/bq/taskspb"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func init() {
	RegisterTQTasks()
}

func setupExportMocks() (context.Context, testclock.TestClock, *tqtesting.Scheduler) {
	ctx, tc := testclock.UseTime(context.Background(), testclock.TestRecentTimeUTC)
	ctx = memory.Use(ctx)
	ctx, skdr := tq.TestingContext(ctx, nil)
	return ctx, tc, skdr
}

func TestExportStateCleanup(t *testing.T) {
	t.Parallel()

	Convey("With mocks", t, func() {
		setup := func() (context.Context, testclock.TestClock, *tqtesting.Scheduler) {
			ctx, tc := testclock.UseTime(context.Background(), testclock.TestRecentTimeUTC)
			ctx = memory.Use(ctx)
			ctx, skdr := tq.TestingContext(ctx, nil)
			return ctx, tc, skdr
		}
		Convey("cron deletes age(exportState.Created) >= 24hrs", func() {
			const n = 200
			ctx, tc, _ := setup()
			datastore.GetTestable(ctx).AutoIndex(true)
			datastore.GetTestable(ctx).Consistent(true)
			now := tc.Now()
			newest := now.Add(-2 * time.Hour)
			oldest := now.Add(-48 * time.Hour)
			ents := make([]*ExportState, 0, n*2)
			for i := 0; i < n; i++ {
				oldest = oldest.Add(-exportDuration)
				ents = append(ents, &ExportState{
					Key: exportStateKey(ctx, &taskspb.CreateExportTask{
						Start:        timestamppb.New(oldest),
						Duration:     durationpb.New(exportDuration),
						CloudProject: "foo",
						Dataset:      "bar",
						TableName:    TaskRequests,
					}),
					CreatedAt: oldest,
				})

				newest = newest.Add(exportDuration)
				ents = append(ents, &ExportState{
					Key: exportStateKey(ctx, &taskspb.CreateExportTask{
						Start:        timestamppb.New(newest),
						Duration:     durationpb.New(exportDuration),
						CloudProject: "foo",
						Dataset:      "bar",
						TableName:    TaskRequests,
					}),
					CreatedAt: newest,
				})
			}
			So(datastore.Put(ctx, ents), ShouldBeNil)
			So(CleanupExportState(ctx), ShouldBeNil)
			q := datastore.NewQuery(exportStateKind)
			count := 0
			cu := now.Add(-maxExportStateAge)
			err := datastore.Run(ctx, q, func(e *ExportState) error {
				if e.CreatedAt.After(cu) {
					count += 1
					return nil
				}
				return errors.New(fmt.Sprintf("Too recent: %+v, co: %s, now: %s", e, cu, now))
			})
			So(err, ShouldBeNil)
			So(count, ShouldEqual, n)
		})
	})
}

func TestCreateExportTask(t *testing.T) {
	t.Parallel()

	// TODO(jonahhooper) Add custom error handler to test failure to schedule
	// a task.
	// See: https://crrev.com/c/5054492/11..14/swarming/server/bq/export.go#b97
	Convey("With mocks", t, func() {
		Convey("Creates 4 ExportTasks", func() {
			ctx, tc, skdr := setupExportMocks()
			cutoff := tc.Now().UTC().Add(-latestAge)
			start := cutoff.Add(-time.Minute)
			// It appears that datastore testing implementation strips away
			// nanosecond time precision.
			// Truncate by microsecond matches this behaviour in UTs
			start = start.Truncate(time.Microsecond)
			state := ExportSchedule{
				Key:        exportScheduleKey(ctx, TaskRequests),
				NextExport: start,
			}
			err := datastore.Put(ctx, &state)
			So(err, ShouldBeNil)
			err = ScheduleExportTasks(ctx, "foo", "bar", TaskRequests)
			So(err, ShouldBeNil)
			expected := []*taskspb.CreateExportTask{
				{
					CloudProject: "foo",
					Dataset:      "bar",
					TableName:    TaskRequests,
					Start:        timestamppb.New(start),
					Duration:     durationpb.New(exportDuration),
				},
				{
					CloudProject: "foo",
					Dataset:      "bar",
					TableName:    TaskRequests,
					Start:        timestamppb.New(start.Add(1 * exportDuration)),
					Duration:     durationpb.New(exportDuration),
				},
				{
					CloudProject: "foo",
					Dataset:      "bar",
					TableName:    TaskRequests,
					Start:        timestamppb.New(start.Add(2 * exportDuration)),
					Duration:     durationpb.New(exportDuration),
				},
				{
					CloudProject: "foo",
					Dataset:      "bar",
					TableName:    TaskRequests,
					Start:        timestamppb.New(start.Add(3 * exportDuration)),
					Duration:     durationpb.New(exportDuration),
				},
			}
			So(skdr.Tasks(), ShouldHaveLength, len(expected))
			payloads := make([]*taskspb.CreateExportTask, len(expected))
			for idx, tsk := range skdr.Tasks().Payloads() {
				payloads[idx] = tsk.(*taskspb.CreateExportTask)
			}
			// We don't care about order and the test scheduler doesn't appear
			// to return results in order all the time so sort results by time
			sort.Slice(payloads, func(i, j int) bool {
				return payloads[i].Start.AsTime().Before(payloads[j].Start.AsTime())
			})
			So(payloads, ShouldResembleProto, expected)
			err = datastore.Get(ctx, &state)
			So(err, ShouldBeNil)
			So(state.NextExport, ShouldEqual, start.Add(4*exportDuration))
		})
		Convey("Creates 0 export tasks if ExportSchedule doesn't exist", func() {
			ctx, tc, skdr := setupExportMocks()
			err := ScheduleExportTasks(ctx, "foo", "bar", TaskRequests)
			So(err, ShouldBeNil)
			So(skdr.Tasks(), ShouldBeEmpty)
			state := ExportSchedule{Key: exportScheduleKey(ctx, TaskRequests)}
			err = datastore.Get(ctx, &state)
			So(err, ShouldBeNil)
			So(state.NextExport, ShouldEqual, tc.Now().Truncate(time.Minute))
		})
		Convey("We cannot create more than 20 tasks at a time", func() {
			ctx, tc, skdr := setupExportMocks()
			start := tc.Now().Add(-(2 + 10) * time.Minute).Truncate(time.Minute)
			state := ExportSchedule{
				Key:        exportScheduleKey(ctx, TaskRequests),
				NextExport: start,
			}
			So(datastore.Put(ctx, &state), ShouldBeNil)
			err := ScheduleExportTasks(ctx, "foo", "bar", TaskRequests)
			So(err, ShouldBeNil)
			So(skdr.Tasks(), ShouldHaveLength, 20)
		})
		Convey("We cannot schedule an exportTask in the future", func() {
			ctx, tc, skdr := setupExportMocks()
			start := tc.Now().Add(5 * time.Minute)
			state := ExportSchedule{
				Key:        exportScheduleKey(ctx, TaskRequests),
				NextExport: start,
			}
			So(datastore.Put(ctx, &state), ShouldBeNil)
			err := ScheduleExportTasks(ctx, "foo", "bar", TaskRequests)
			So(err, ShouldBeNil)
			So(skdr.Tasks(), ShouldHaveLength, 0)
		})
	})
}

func TestExportToBigQuery(t *testing.T) {
	Convey("With mocks", t, func() {
		Convey(`Happy path: empty initial ExportState`, func() {
			ctx, tc, _ := setupExportMocks()
			task := &taskspb.CreateExportTask{
				TableName:    "task_requests",
				Dataset:  "foo",
				CloudProject: "bar",
				Start:        timestamppb.New(tc.Now()),
				Duration:     durationpb.New(exportDuration),
			}
			results := []proto.Message{
				&bqpb.TaskRequest{
					Name: "task 1",
				},
				&bqpb.TaskRequest{
					Name: "task 2",
				},
			}
			expected := make([][]byte, 0, len(results))
			for _, r := range results {
				b, err := proto.Marshal(r)
				So(err, ShouldBeNil)
				expected = append(expected, b)
			}
			query := &mockQueryHandler{
				queryDataMock: func(ctx context.Context, handleResults func(context.Context, []proto.Message) error) error {
					for i := 0; i < len(results); i++ {
						if err := handleResults(ctx, results[i:i+1]); err != nil {
							return err
						}
					}
					return nil
				},
				descriptorProtoMock: func() *descriptorpb.DescriptorProto {
					tr := &bqpb.TaskRequest{}
					return protodesc.ToDescriptorProto(tr.ProtoReflect().Descriptor())
				},
			}
			wsn := "abc"
			actual := make([][]byte, len(results))
			i := 0
			sc := &mockStreamClient{
				streamNameMock: wsn,
				appendRowsMock: func(ctx context.Context, rows [][]byte) (resultWaiter, error) {
					return func(ctx context.Context) error {
						actual[i] = rows[0]
						i += 1
						return nil
					}, nil
				},
				finalizeMock: func(ctx context.Context) error {
					return nil
				},
			}
			client := &mockWriteClient{
				getWriteStreamMock: func(ctx context.Context, name string) (*storagepb.WriteStream, error) {
					return nil, nil
				},
				newStreamClientMock: func(ctx context.Context, tableID string, m *descriptorpb.DescriptorProto) (streamClient, error) {
					return sc, nil
				},
				batchCommitStreamMock: func(ctx context.Context, tableID, writeStreamName string) error {
					return nil
				},
			}
			g, _ := errgroup.WithContext(ctx)
			writer := &bqWriter{
				maxSizePerWrite: defaultMaxSize,
				stream: sc,
				results: g,

			}
			ctx = memlogger.Use(ctx)
			err := exportToBigQuery(ctx, task, writer, query, client)
			memlogger.MustDumpStdout(ctx)
			So(err, ShouldBeNil)
			So(actual, ShouldContain, expected[0])
			So(actual, ShouldContain, expected[1])
			es := ExportState{ Key: exportStateKey(ctx, task) }
			So(datastore.Get(ctx, &es), ShouldBeNil)
			So(es.WriteStreamName, ShouldEqual, wsn)
			So(es.CreatedAt, ShouldEqual, tc.Now().Truncate(time.Microsecond))
		})
	})
}
