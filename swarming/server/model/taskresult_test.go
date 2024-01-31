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

	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/swarming/server/acls"

	apipb "go.chromium.org/luci/swarming/proto/api_v2"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestResultDBInfo(t *testing.T) {
	t.Parallel()

	Convey("ToProto", t, func() {
		Convey("nil", func() {
			r := ResultDBInfo{}
			So(r.ToProto(), ShouldBeNil)
		})
		Convey("ok", func() {
			r := ResultDBInfo{Hostname: "abc.com", Invocation: "1234acb"}
			So(r.ToProto(), ShouldResembleProto, apipb.ResultDBInfo{
				Hostname:   "abc.com",
				Invocation: "1234acb",
			})
		})
	})
}

func TestTaskResult(t *testing.T) {
	t.Parallel()
	var testTime = time.Date(2023, time.January, 1, 2, 3, 4, 0, time.UTC)

	Convey("With Datastore", t, func() {
		ctx := memory.Use(context.Background())

		reqKey, err := TaskIDToRequestKey(ctx, "65aba3a3e6b99310")
		So(err, ShouldBeNil)

		fullyPopulated := TaskResultSummary{
			TaskResultCommon: TaskResultCommon{
				State:               apipb.TaskState_COMPLETED,
				Modified:            testTime,
				BotVersion:          "bot_version_123",
				BotDimensions:       BotDimensions{"os": []string{"linux"}, "cpu": []string{"x86_64"}},
				BotIdleSince:        datastore.NewUnindexedOptional(testTime.Add(-30 * time.Minute)),
				BotLogsCloudProject: "example-cloud-project",
				ServerVersions:      []string{"v1.0"},
				CurrentTaskSlice:    1,
				Started:             datastore.NewIndexedNullable(testTime.Add(-1 * time.Hour)),
				Completed:           datastore.NewIndexedNullable(testTime),
				DurationSecs:        datastore.NewUnindexedOptional(3600.0),
				ExitCode:            datastore.NewUnindexedOptional(int64(0)),
				Failure:             false,
				InternalFailure:     false,
				StdoutChunks:        10,
				CASOutputRoot: CASReference{
					CASInstance: "cas-instance",
					Digest: CASDigest{
						Hash:      "cas-hash",
						SizeBytes: 1024,
					},
				},
				CIPDPins: CIPDInput{
					Server: "https://example.cipd.server",
					ClientPackage: CIPDPackage{
						PackageName: "client_pkg",
						Version:     "1.0.0",
						Path:        "client",
					},
				},
				ResultDBInfo: ResultDBInfo{
					Hostname:   "results.api.example.dev",
					Invocation: "inv123",
				},
			},
			Key:                  TaskResultSummaryKey(ctx, reqKey),
			BotID:                datastore.NewUnindexedOptional("bot123"),
			Created:              testTime.Add(-2 * time.Hour),
			Tags:                 []string{"tag1", "tag2"},
			RequestName:          "example-request",
			RequestUser:          "user@example.com",
			RequestPriority:      50,
			RequestAuthenticated: "authenticated-user@example.com",
			RequestRealm:         "example-realm",
			RequestPool:          "example-pool",
			RequestBotID:         "bot123",
			PropertiesHash:       datastore.NewIndexedOptional([]byte("prop-hash")),
			TryNumber:            datastore.NewIndexedNullable(int64(1)),
			CostUSD:              0.05,
			CostSavedUSD:         0.00,
			DedupedFrom:          "",
			ExpirationDelay:      datastore.NewUnindexedOptional(0.0),
		}

		// Can round-trip.
		So(datastore.Put(ctx, &fullyPopulated), ShouldBeNil)
		loaded := TaskResultSummary{Key: TaskResultSummaryKey(ctx, reqKey)}
		So(datastore.Get(ctx, &loaded), ShouldBeNil)
		So(loaded, ShouldResemble, fullyPopulated)
	})

	Convey("ToProtoFunctions", t, func() {
		ctx := memory.Use(context.Background())

		reqKey, err := TaskIDToRequestKey(ctx, "65aba3a3e6b99310")
		So(err, ShouldBeNil)

		fullyPopulated := TaskResultSummary{
			TaskResultCommon: TaskResultCommon{
				State:               apipb.TaskState_COMPLETED,
				Modified:            testTime,
				BotVersion:          "bot_version_123",
				BotDimensions:       BotDimensions{"os": []string{"linux"}, "cpu": []string{"x86_64"}},
				BotIdleSince:        datastore.NewUnindexedOptional(testTime.Add(-30 * time.Minute)),
				BotLogsCloudProject: "example-cloud-project",
				ServerVersions:      []string{"v1.0"},
				CurrentTaskSlice:    1,
				Started:             datastore.NewIndexedNullable(testTime.Add(-1 * time.Hour)),
				Completed:           datastore.NewIndexedNullable(testTime),
				DurationSecs:        datastore.NewUnindexedOptional(3600.0),
				ExitCode:            datastore.NewUnindexedOptional(int64(0)),
				Failure:             false,
				InternalFailure:     false,
				StdoutChunks:        10,
				CASOutputRoot: CASReference{
					CASInstance: "cas-instance",
					Digest: CASDigest{
						Hash:      "cas-hash",
						SizeBytes: 1024,
					},
				},
				CIPDPins: CIPDInput{
					Server: "https://example.cipd.server",
					ClientPackage: CIPDPackage{
						PackageName: "client_pkg",
						Version:     "1.0.0",
						Path:        "client",
					},
				},
				ResultDBInfo: ResultDBInfo{
					Hostname:   "results.api.example.dev",
					Invocation: "inv123",
				},
				MissingCIPD: []CIPDPackage{
					{
						PackageName: "package",
						Version:     "version",
						Path:        "path",
					},
				},
				MissingCAS: []CASReference{
					{
						CASInstance: "cas-instance",
						Digest: CASDigest{
							Hash:      "hash",
							SizeBytes: int64(100),
						},
					},
				},
			},
			Key:                  TaskResultSummaryKey(ctx, reqKey),
			BotID:                datastore.NewUnindexedOptional("bot123"),
			Created:              testTime.Add(-2 * time.Hour),
			Tags:                 []string{"tag1", "tag2"},
			RequestName:          "example-request",
			RequestUser:          "user@example.com",
			RequestPriority:      50,
			RequestAuthenticated: "authenticated-user@example.com",
			RequestRealm:         "example-realm",
			RequestPool:          "example-pool",
			RequestBotID:         "bot123",
			PropertiesHash:       datastore.NewIndexedOptional([]byte("prop-hash")),
			TryNumber:            datastore.NewIndexedNullable(int64(1)),
			CostUSD:              0.05,
			CostSavedUSD:         0.00,
			DedupedFrom:          "",
			ExpirationDelay:      datastore.NewUnindexedOptional(0.0),
		}

		Convey("AbandonedTSToProto", func() {
			Convey("ok", func() {
				trs := TaskResultSummary{
					TaskResultCommon: TaskResultCommon{
						Abandoned: datastore.NewIndexedNullable(testTime),
					},
				}
				So(trs.AbandonedTSToProto(), ShouldResembleProto, &timestamppb.Timestamp{
					Seconds: int64(1672538584),
				})
			})

			Convey("nil", func() {
				So(fullyPopulated.AbandonedTSToProto(), ShouldBeNil)
			})
		})

		Convey("CIPDPinsToProto", func() {
			Convey("ok", func() {
				So(fullyPopulated.CIPDPinsToProto(), ShouldResembleProto, &apipb.CipdPins{
					ClientPackage: &apipb.CipdPackage{
						PackageName: "client_pkg",
						Version:     "1.0.0",
						Path:        "client",
					},
				})
			})

			Convey("nil", func() {
				trs := TaskResultSummary{}
				So(trs.CIPDPinsToProto(), ShouldBeNil)
			})
		})

		Convey("CompletedTSToProto", func() {
			Convey("ok", func() {
				So(fullyPopulated.CompletedTSToProto(), ShouldResembleProto, &timestamppb.Timestamp{
					Seconds: int64(1672538584),
				})
			})

			Convey("nil", func() {
				trs := TaskResultSummary{}
				So(trs.CompletedTSToProto(), ShouldBeNil)
			})
		})

		Convey("CreatedTSToProto", func() {
			Convey("ok", func() {
				So(fullyPopulated.CreatedTSToProto(), ShouldResembleProto, &timestamppb.Timestamp{
					Seconds: int64(1672531384),
				})
			})

			Convey("nil", func() {
				trs := TaskResultSummary{}
				So(trs.CreatedTSToProto(), ShouldBeNil)
			})
		})

		Convey("MissingCASToProto", func() {
			Convey("ok", func() {
				So(fullyPopulated.MissingCASToProto(), ShouldResembleProto, []*apipb.CASReference{
					{
						CasInstance: "cas-instance",
						Digest: &apipb.Digest{
							Hash:      "hash",
							SizeBytes: int64(100),
						},
					},
				})
			})

			Convey("nil", func() {
				trs := TaskResultSummary{}
				So(trs.MissingCASToProto(), ShouldBeNil)
			})
		})

		Convey("MissingCIPDToProto", func() {
			Convey("ok", func() {
				So(fullyPopulated.MissingCIPDToProto(), ShouldResembleProto, []*apipb.CipdPackage{
					{
						PackageName: "package",
						Version:     "version",
						Path:        "path",
					},
				})
			})

			Convey("nil", func() {
				trs := TaskResultSummary{}
				So(trs.MissingCIPDToProto(), ShouldBeNil)
			})
		})

		Convey("ModifiedTSToProto", func() {
			Convey("ok", func() {
				So(fullyPopulated.ModifiedTSToProto(), ShouldResembleProto, &timestamppb.Timestamp{
					Seconds: int64(1672538584),
				})
			})

			Convey("nil", func() {
				trs := TaskResultSummary{}
				So(trs.ModifiedTSToProto(), ShouldBeNil)
			})
		})

		Convey("StartedTSToProto", func() {
			Convey("ok", func() {
				So(fullyPopulated.StartedTSToProto(), ShouldResembleProto, &timestamppb.Timestamp{
					Seconds: int64(1672534984),
				})
			})

			Convey("nil", func() {
				trs := TaskResultSummary{}
				So(trs.StartedTSToProto(), ShouldBeNil)
			})
		})
	})

	Convey("CostsUSD", t, func() {
		Convey("ok", func() {
			trs := TaskResultSummary{CostUSD: 100.00}
			So(trs.CostsUSD(), ShouldEqual, []float32{float32(100)})
		})

		Convey("nil", func() {
			trs := TaskResultSummary{}
			So(trs.CostsUSD(), ShouldBeNil)
		})
	})

	Convey("PerformanceStats", t, func() {
		ctx := memory.Use(context.Background())
		reqKey, err := TaskIDToRequestKey(ctx, "65aba3a3e6b99310")
		So(err, ShouldBeNil)

		Convey("ok", func() {
			trs := TaskResultSummary{
				Key: TaskResultSummaryKey(ctx, reqKey),
			}
			ps := PerformanceStats{
				Key:                  PerformanceStatsKey(ctx, reqKey),
				BotOverheadSecs:      1,
				CacheTrim:            OperationStats{DurationSecs: 2},
				PackageInstallation:  OperationStats{DurationSecs: 3},
				NamedCachesInstall:   OperationStats{DurationSecs: 4},
				NamedCachesUninstall: OperationStats{DurationSecs: 5},
				Cleanup:              OperationStats{DurationSecs: 6},
				IsolatedDownload:     CASOperationStats{DurationSecs: 7},
				IsolatedUpload:       CASOperationStats{DurationSecs: 7},
			}
			So(datastore.Put(ctx, &trs, &ps), ShouldBeNil)
			So(trs.PerformanceStats(ctx), ShouldEqual, &ps)
		})

		Convey("nil", func() {
			trs := TaskResultSummary{
				Key: TaskResultSummaryKey(ctx, reqKey),
			}
			So(trs.PerformanceStats(ctx), ShouldBeNil)
		})
	})

	Convey("TaskAuthInfo", t, func() {
		ctx := memory.Use(context.Background())
		reqKey, err := TaskIDToRequestKey(ctx, "65aba3a3e6b99310")
		So(err, ShouldBeNil)

		Convey("ok", func() {
			trs := TaskResultSummary{
				Key:                  TaskResultSummaryKey(ctx, reqKey),
				RequestAuthenticated: "authenticated-user@example.com",
				RequestRealm:         "example-realm",
				RequestPool:          "example-pool",
				RequestBotID:         "bot123",
			}

			So(trs.TaskAuthInfo(), ShouldEqual, acls.TaskAuthInfo{
				TaskID:    "65aba3a3e6b99310",
				Realm:     "example-realm",
				Pool:      "example-pool",
				BotID:     "bot123",
				Submitter: identity.Identity("authenticated-user@example.com"),
			})
		})

		Convey("mostly nil", func() {
			trs := TaskResultSummary{
				Key: TaskResultSummaryKey(ctx, reqKey),
			}
			So(trs.TaskAuthInfo(), ShouldEqual, acls.TaskAuthInfo{
				TaskID: "65aba3a3e6b99310",
			})
		})
	})
}

func TestPerformanceStats(t *testing.T) {
	t.Parallel()

	Convey("With Datastore", t, func() {
		ctx := memory.Use(context.Background())

		reqKey, err := TaskIDToRequestKey(ctx, "65aba3a3e6b99310")
		So(err, ShouldBeNil)

		fullyPopulated := PerformanceStats{
			Key:                  PerformanceStatsKey(ctx, reqKey),
			BotOverheadSecs:      1,
			CacheTrim:            OperationStats{DurationSecs: 2},
			PackageInstallation:  OperationStats{DurationSecs: 3},
			NamedCachesInstall:   OperationStats{DurationSecs: 4},
			NamedCachesUninstall: OperationStats{DurationSecs: 5},
			Cleanup:              OperationStats{DurationSecs: 6},
			IsolatedDownload:     CASOperationStats{DurationSecs: 7},
			IsolatedUpload:       CASOperationStats{DurationSecs: 7},
		}
		So(datastore.Put(ctx, &fullyPopulated), ShouldBeNil)
		loaded := PerformanceStats{Key: PerformanceStatsKey(ctx, reqKey)}
		So(datastore.Get(ctx, &loaded), ShouldBeNil)
		So(loaded, ShouldResemble, fullyPopulated)
	})
}

func TestOperationStats(t *testing.T) {
	t.Parallel()

	Convey("ToProto", t, func() {
		Convey("nil", func() {
			r := OperationStats{}
			So(r.ToProto(), ShouldBeNil)
		})

		Convey("ok", func() {
			r := OperationStats{DurationSecs: 1}
			So(r.ToProto(), ShouldResembleProto, apipb.OperationStats{
				Duration: 1,
			})
		})

	})
}

func TestCASOperationStats(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	Convey("ToProto", t, func() {
		Convey("nil", func() {
			r := CASOperationStats{}
			So(r.ToProto(ctx), ShouldBeNil)
		})

		Convey("ok", func() {
			r := CASOperationStats{
				DurationSecs: 1,
				InitialItems: 2,
				InitialSize:  3,
				ItemsCold:    []byte("100"),
				ItemsHot:     []byte("101"),
			}
			itemsColdBytes, err := Pack([]int64{1, 2, 3})
			So(err, ShouldBeNil)
			itemsHotBytes, err := Pack([]int64{4, 5, 5, 6})
			So(err, ShouldBeNil)
			r.ItemsCold = itemsColdBytes
			r.ItemsHot = itemsHotBytes
			So(r.ToProto(ctx), ShouldResembleProto, apipb.CASOperationStats{
				Duration:            1,
				InitialNumberItems:  2,
				InitialSize:         3,
				ItemsCold:           itemsColdBytes,
				ItemsHot:            itemsHotBytes,
				NumItemsCold:        3,
				TotalBytesItemsCold: 6,
				NumItemsHot:         4,
				TotalBytesItemsHot:  20,
			})
		})
	})
}
