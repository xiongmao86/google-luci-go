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

package model

import (
	"context"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"google.golang.org/protobuf/types/known/timestamppb"

	. "go.chromium.org/luci/common/testing/assertions"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	bqpb "go.chromium.org/luci/swarming/proto/api"
	configpb "go.chromium.org/luci/swarming/proto/config"
)

func createSampleTaskRequest(key *datastore.Key, testTime time.Time) TaskRequest {
	taskSlice := func(val string, exp time.Time) TaskSlice {
		return TaskSlice{
			Properties: TaskProperties{
				Idempotent: true,
				Dimensions: TaskDimensions{
					"d1": {"v1", "v2"},
					"d2": {val},
				},
				ExecutionTimeoutSecs: 123,
				GracePeriodSecs:      456,
				IOTimeoutSecs:        789,
				Command:              []string{"run", val},
				RelativeCwd:          "./rel/cwd",
				Env: Env{
					"k1": "v1",
					"k2": val,
				},
				EnvPrefixes: EnvPrefixes{
					"p1": {"v1", "v2"},
					"p2": {val},
				},
				Caches: []CacheEntry{
					{Name: "n1", Path: "p1"},
					{Name: "n2", Path: "p2"},
				},
				CASInputRoot: CASReference{
					CASInstance: "cas-inst",
					Digest: CASDigest{
						Hash:      "cas-hash",
						SizeBytes: 1234,
					},
				},
				CIPDInput: CIPDInput{
					Server: "server",
					ClientPackage: CIPDPackage{
						PackageName: "client-package",
						Version:     "client-version",
					},
					Packages: []CIPDPackage{
						{
							PackageName: "pkg1",
							Version:     "ver1",
							Path:        "path1",
						},
						{
							PackageName: "pkg2",
							Version:     "ver2",
							Path:        "path2",
						},
					},
				},
				Outputs:        []string{"o1", "o2"},
				HasSecretBytes: true,
				Containment: Containment{
					LowerPriority:             true,
					ContainmentType:           ContainmentNotSpecified,
					LimitProcesses:            456,
					LimitTotalCommittedMemory: 789,
				},
			},
			ExpirationSecs:  int64(exp.Sub(testTime).Seconds()),
			WaitForCapacity: true,
		}
	}
	return TaskRequest{
		Key:     key,
		TxnUUID: "txn-uuid",
		TaskSlices: []TaskSlice{
			taskSlice("a", testTime.Add(10*time.Minute)),
			taskSlice("b", testTime.Add(20*time.Minute)),
		},
		Created:              testTime,
		Expiration:           testTime.Add(20 * time.Minute),
		Name:                 "name",
		ParentTaskID:         datastore.Nullable[string, datastore.Indexed]{},
		Authenticated:        "user:authenticated",
		User:                 "user",
		Tags:                 []string{"tag1", "tag2"},
		ManualTags:           []string{"tag1"},
		ServiceAccount:       "service-account",
		Realm:                "realm",
		RealmsEnabled:        true,
		SchedulingAlgorithm:  configpb.Pool_SCHEDULING_ALGORITHM_FIFO,
		Priority:             123,
		BotPingToleranceSecs: 456,
		RBEInstance:          "rbe-instance",
		PubSubTopic:          "pubsub-topic",
		PubSubAuthToken:      "pubsub-auth-token",
		PubSubUserData:       "pubsub-user-data",
		ResultDBUpdateToken:  "resultdb-update-token",
		ResultDB:             ResultDBConfig{Enable: true},
		HasBuildTask:         true,
	}
}

func createSampleBQTaskRequest(taskID string, testTime time.Time) *bqpb.TaskRequest {
	taskSlice := func(val string, exp time.Time) *bqpb.TaskSlice {
		return &bqpb.TaskSlice{
			Properties: &bqpb.TaskProperties{
				Idempotent: true,
				Dimensions: []*bqpb.StringListPair{
					{
						Key:    "d1",
						Values: []string{"v1", "v2"},
					},
					{
						Key:    "d2",
						Values: []string{val},
					},
				},
				ExecutionTimeout: seconds(123),
				GracePeriod:      seconds(456),
				IoTimeout:        seconds(789),
				Command:          []string{"run", val},
				RelativeCwd:      "./rel/cwd",
				Env: []*bqpb.StringPair{
					{
						Key:   "k1",
						Value: "v1",
					},
					{
						Key:   "k2",
						Value: val,
					},
				},
				EnvPaths: []*bqpb.StringListPair{
					{
						Key:    "p1",
						Values: []string{"v1", "v2"},
					},
					{
						Key:    "p2",
						Values: []string{val},
					},
				},
				NamedCaches: []*bqpb.NamedCacheEntry{
					{Name: "n1", DestPath: "p1"},
					{Name: "n2", DestPath: "p2"},
				},
				CasInputRoot: &bqpb.CASReference{
					CasInstance: "cas-inst",
					Digest: &bqpb.Digest{
						Hash:      "cas-hash",
						SizeBytes: 1234,
					},
				},
				CipdInputs: []*bqpb.CIPDPackage{
					{
						PackageName: "pkg1",
						Version:     "ver1",
						DestPath:    "path1",
					},
					{
						PackageName: "pkg2",
						Version:     "ver2",
						DestPath:    "path2",
					},
				},
				Outputs:        []string{"o1", "o2"},
				HasSecretBytes: true,
				Containment: &bqpb.Containment{
					ContainmentType: bqpb.Containment_NOT_SPECIFIED,
				},
			},
			Expiration:      seconds(int64(exp.Sub(testTime).Seconds())),
			WaitForCapacity: true,
		}
	}
	return &bqpb.TaskRequest{
		TaskId: taskID,
		TaskSlices: []*bqpb.TaskSlice{
			taskSlice("a", testTime.Add(10*time.Minute)),
			taskSlice("b", testTime.Add(20*time.Minute)),
		},
		Name:             "name",
		CreateTime:       timestamppb.New(testTime),
		ParentTaskId:     "",
		Authenticated:    "authenticated",
		User:             "user",
		Tags:             []string{"tag1", "tag2"},
		ServiceAccount:   "service-account",
		Realm:            "realm",
		Priority:         123,
		BotPingTolerance: seconds(456),
		PubsubNotification: &bqpb.PubSub{
			Topic:    "pubsub-topic",
			Userdata: "pubsub-user-data",
		},
		Resultdb: &bqpb.ResultDBCfg{Enable: true},
	}
}

func TestTaskRequestConversion(t *testing.T) {
	t.Parallel()
	var testTime = time.Date(2023, time.January, 1, 2, 3, 4, 0, time.UTC)
	ctx := memory.Use(context.Background())
	Convey("Convert TaskRequest with empty parent task", t, func() {
		taskID := "65aba3a3e6b99310"
		key, err := PackTaskRequestKey(ctx, taskID)
		So(err, ShouldBeNil)
		sampleRequest := createSampleTaskRequest(key, testTime)
		expected := createSampleBQTaskRequest(taskID, testTime)
		actual, err := sampleRequest.ToBQProto(ctx, true)
		So(err, ShouldBeNil)
		So(actual, ShouldResembleProto, expected)
	})

	Convey("Converting empty EnvPrefixes works", t, func() {
		taskID := "65aba3a3e6b99310"
		key, err := PackTaskRequestKey(ctx, taskID)
		So(err, ShouldBeNil)
		sampleRequest := createSampleTaskRequest(key, testTime)
		// Set this field to zero
		sampleRequest.TaskSlices[0].Properties.EnvPrefixes = make(EnvPrefixes)

		// Set this list to zero too
		expected := createSampleBQTaskRequest(taskID, testTime)
		expected.TaskSlices[0].Properties.EnvPaths = make([]*bqpb.StringListPair, 0)
		actual, err := sampleRequest.ToBQProto(ctx, true)
		So(err, ShouldBeNil)
		So(actual, ShouldResembleProto, expected)
	})

	Convey("Convert TaskRequest with parents", t, func() {
		// Create the grandparent
		grandParentID := "65aba3a3e6c99310"
		taskID := "65aba3a3e6a99310"
		grandParentKey, err := PackTaskRequestKey(ctx, grandParentID)
		So(err, ShouldBeNil)
		grandParentTask := createSampleTaskRequest(grandParentKey, testTime.Add(-5*time.Minute))
		err = datastore.Put(ctx, &grandParentTask)
		So(err, ShouldBeNil)

		// Create the parent
		parentID := "65aba3a3e6b99310"
		parentKey, err := PackTaskRequestKey(ctx, parentID)
		So(err, ShouldBeNil)
		parentTask := createSampleTaskRequest(parentKey, testTime.Add(-5*time.Minute))
		parentTask.ParentTaskID = datastore.NewIndexedNullable(grandParentID)
		err = datastore.Put(ctx, &parentTask)
		So(err, ShouldBeNil)

		// Create the lowest task on the ladder
		taskKey, err := PackTaskRequestKey(ctx, taskID)
		So(err, ShouldBeNil)
		task := createSampleTaskRequest(taskKey, testTime)
		task.ParentTaskID = datastore.NewIndexedNullable(parentID)
		err = datastore.Put(ctx, &task)
		So(err, ShouldBeNil)
		// Load it back, in case this somehow changes the state
		loadedTask := TaskRequest{Key: taskKey}
		err = datastore.Get(ctx, &loadedTask)
		So(err, ShouldBeNil)

		// Created the expected bqpb.TaskRequest
		expected := createSampleBQTaskRequest(taskID, testTime)
		// Exporter should look up the grandParentID to create the task
		expected.RootTaskId = grandParentID[0:len(grandParentID)-1] + "0"
		expected.RootRunId = grandParentID
		expected.ParentTaskId = parentID[0:len(parentID)-1] + "0"
		expected.ParentRunId = parentID

		// Finally run the test
		actual, err := loadedTask.ToBQProto(ctx, true)
		So(err, ShouldBeNil)
		So(actual, ShouldResembleProto, expected)
	})
}
