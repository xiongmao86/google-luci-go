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

// Package bq implements the export of datastore objects to bigquery for analytics
// See go/swarming/bq for more information.
package bq

import (
	// TODO(jonahhooper) use the `slices` module for sorting when it can be used on appengine again.
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/data/packedintset"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	bqpb "go.chromium.org/luci/swarming/proto/api"
	"go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
)

func seconds(secs int64) *durationpb.Duration {
	return durationpb.New(time.Duration(secs) * time.Second)
}

func sortedDimensionKeys[K ~string, V any](dims map[K]V) []string {
	keys := make([]string, 0, len(dims))
	for k, _ := range dims {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	return keys
}

func taskProperties(tp *model.TaskProperties) *bqpb.TaskProperties {
	inputPackages := make([]*bqpb.CIPDPackage, len(tp.CIPDInput.Packages))
	for i, pack := range tp.CIPDInput.Packages {
		inputPackages[i] = &bqpb.CIPDPackage{
			PackageName: pack.PackageName,
			Version:     pack.Version,
			DestPath:    pack.Path,
		}
	}

	namedCaches := make([]*bqpb.NamedCacheEntry, len(tp.Caches))
	for i, cache := range tp.Caches {
		namedCaches[i] = &bqpb.NamedCacheEntry{
			Name:     cache.Name,
			DestPath: cache.Path,
		}
	}

	dimensions := make([]*bqpb.StringListPair, len(tp.Dimensions))
	dimKeys := sortedDimensionKeys(tp.Dimensions)
	for i, key := range dimKeys {
		values := tp.Dimensions[key]
		sorted := append(make([]string, 0, len(values)), values...)
		sort.Strings(sorted)
		dimensions[i] = &bqpb.StringListPair{
			Key:    key,
			Values: values,
		}
	}

	env := make([]*bqpb.StringPair, len(tp.Env))
	envKeys := sortedDimensionKeys(tp.Env)
	for i, key := range envKeys {
		env[i] = &bqpb.StringPair{
			Key:   key,
			Value: tp.Env[key],
		}
	}

	envPaths := make([]*bqpb.StringListPair, len(tp.EnvPrefixes))
	envPathsKeys := sortedDimensionKeys(tp.EnvPrefixes)
	for i, key := range envPathsKeys {
		values := tp.EnvPrefixes[key]
		envPaths[i] = &bqpb.StringListPair{
			Key:    key,
			Values: values,
		}
	}

	containmentType := bqpb.Containment_NOT_SPECIFIED
	switch tp.Containment.ContainmentType {
	case apipb.ContainmentType_NONE:
		containmentType = bqpb.Containment_NONE
	case apipb.ContainmentType_AUTO:
		containmentType = bqpb.Containment_AUTO
	case apipb.ContainmentType_JOB_OBJECT:
		containmentType = bqpb.Containment_JOB_OBJECT
	}

	return &bqpb.TaskProperties{
		CipdInputs:       inputPackages,
		NamedCaches:      namedCaches,
		Command:          tp.Command,
		RelativeCwd:      tp.RelativeCwd,
		HasSecretBytes:   tp.HasSecretBytes,
		Dimensions:       dimensions,
		Env:              env,
		EnvPaths:         envPaths,
		ExecutionTimeout: seconds(tp.ExecutionTimeoutSecs),
		IoTimeout:        seconds(tp.IOTimeoutSecs),
		GracePeriod:      seconds(tp.GracePeriodSecs),
		Idempotent:       tp.Idempotent,
		Outputs:          tp.Outputs,
		CasInputRoot: &bqpb.CASReference{
			CasInstance: tp.CASInputRoot.CASInstance,
			Digest: &bqpb.Digest{
				Hash:      tp.CASInputRoot.Digest.Hash,
				SizeBytes: tp.CASInputRoot.Digest.SizeBytes,
			},
		},
		Containment: &bqpb.Containment{
			ContainmentType: containmentType,
		},
	}
}

func taskSlice(ts *model.TaskSlice) *bqpb.TaskSlice {
	// TODO(jonahhooper) implement the property hash calculation
	return &bqpb.TaskSlice{
		Properties:      taskProperties(&ts.Properties),
		Expiration:      seconds(ts.ExpirationSecs),
		WaitForCapacity: ts.WaitForCapacity,
	}
}

func taskRequest(tr *model.TaskRequest) *bqpb.TaskRequest {
	// TODO(jonahhooper) Investigate whether to export root_task_id
	// There is a weird functionality to find root_task_id and root_run_id.
	// It will make our BQ execution quite slow see: https://chromium-review.googlesource.com/c/infra/luci/luci-go/+/5027979/7/swarming/server/model/bqconverter.go#174
	// We should conclusively establish whether we need to do that.
	slices := make([]*bqpb.TaskSlice, len(tr.TaskSlices))
	for i, slice := range tr.TaskSlices {
		slices[i] = taskSlice(&slice)
	}
	out := bqpb.TaskRequest{
		TaskSlices:     slices,
		Priority:       int32(tr.Priority),
		ServiceAccount: tr.ServiceAccount,
		CreateTime:     timestamppb.New(tr.Created),
		Name:           tr.Name,
		Tags:           tr.Tags,
		User:           tr.User,
		Authenticated:  string(tr.Authenticated),
		Realm:          tr.Realm,
		Resultdb: &bqpb.ResultDBCfg{
			Enable: tr.ResultDB.Enable,
		},
		TaskId: model.RequestKeyToTaskID(tr.Key, model.AsRequest),
		PubsubNotification: &bqpb.PubSub{
			Topic:    tr.PubSubTopic,
			Userdata: tr.PubSubUserData,
		},
		BotPingTolerance: seconds(tr.BotPingToleranceSecs),
	}

	return &out
}

var taskStateMapping = map[apipb.TaskState]bqpb.TaskState{
	apipb.TaskState_PENDING:      bqpb.TaskState_PENDING,
	apipb.TaskState_RUNNING:      bqpb.TaskState_RUNNING,
	apipb.TaskState_COMPLETED:    bqpb.TaskState_COMPLETED,
	apipb.TaskState_TIMED_OUT:    bqpb.TaskState_TIMED_OUT,
	apipb.TaskState_KILLED:       bqpb.TaskState_KILLED,
	apipb.TaskState_EXPIRED:      bqpb.TaskState_EXPIRED,
	apipb.TaskState_CANCELED:     bqpb.TaskState_CANCELED,
	apipb.TaskState_NO_RESOURCE:  bqpb.TaskState_NO_RESOURCE,
	apipb.TaskState_CLIENT_ERROR: bqpb.TaskState_CLIENT_ERROR,
}

func taskResultCommon(rc *model.TaskResultCommon) *bqpb.TaskResult {
	out := &bqpb.TaskResult{}

	if rc.Started.IsSet() {
		out.StartTime = timestamppb.New(rc.Started.Get())
	}
	if rc.Completed.IsSet() {
		out.EndTime = timestamppb.New(rc.Completed.Get())
	}
	if rc.Abandoned.IsSet() {
		out.AbandonTime = timestamppb.New(rc.Abandoned.Get())
	}
	if rc.DurationSecs.IsSet() {
		out.Duration = seconds(int64(math.Round(rc.DurationSecs.Get())))
	}
	if rc.BotIdleSince.IsSet() {
		if out.Bot == nil {
			out.Bot = &bqpb.Bot{}
		}
		out.Bot.Info = &bqpb.BotInfo{
			IdleSinceTs: timestamppb.New(rc.BotIdleSince.Get()),
		}
	}
	if len(rc.BotDimensions) != 0 {
		dimKeys := sortedDimensionKeys(rc.BotDimensions)
		// We will always avoid including the botId dimension
		// so we can safely allocate less than 1 to the array.
		botDims := make([]*bqpb.StringListPair, 0, len(rc.BotDimensions)-1)

		for _, k := range dimKeys {
			v := rc.BotDimensions[k]
			sort.Strings(v)
			if k == "id" {
				out.Bot.BotId = v[0]
				continue
			}
			if k == "pool" {
				out.Bot.Pools = append(out.Bot.Pools, v...)
				continue
			}
			botDims = append(botDims, &bqpb.StringListPair{
				Key:    k,
				Values: v,
			})
		}

		if out.Bot == nil {
			out.Bot = &bqpb.Bot{}
		}
		out.Bot.Dimensions = botDims
	}

	out.ServerVersions = rc.ServerVersions

	return out
}

func overheadStats(stats *model.CASOperationStats) *bqpb.TaskOverheadStats {
	sum := func(ns []int64) int64 {
		t := int64(0)
		for _, n := range ns {
			t += n
		}
		return t
	}
	var out *bqpb.TaskOverheadStats

	if len(stats.ItemsCold) != 0 {
		ns, _ := packedintset.Unpack(stats.ItemsCold)
		out = &bqpb.TaskOverheadStats{
			Cold: &bqpb.CASEntriesStats{
				NumItems:        int64(len(ns)),
				TotalBytesItems: sum(ns),
			},
		}
	}

	if len(stats.ItemsHot) != 0 {
		ns, _ := packedintset.Unpack(stats.ItemsHot)
		if out == nil {
			out = &bqpb.TaskOverheadStats{}
		}
		out.Hot = &bqpb.CASEntriesStats{
			NumItems:        int64(len(ns)),
			TotalBytesItems: sum(ns),
		}
	}

	if out != nil {
		out.Duration = seconds(int64(stats.DurationSecs))
		return out
	}

	return nil
}

func performanceStats(perf *model.PerformanceStats) *bqpb.TaskPerformance {
	out := &bqpb.TaskPerformance{}

	d := func(x float64) *durationpb.Duration {
		return seconds(int64(math.Round(x)))
	}

	setup := 0.
	addSetup := func(x float64) *durationpb.Duration {
		if x <= 0 {
			return nil
		}
		if out.SetupOverhead == nil {
			out.SetupOverhead = &bqpb.TaskSetupOverhead{}
		}
		setup += x
		return d(x)
	}

	if s := addSetup(perf.CacheTrim.DurationSecs); s != nil {
		out.SetupOverhead.CacheTrim = &bqpb.CacheTrimOverhead{
			Duration: s,
		}
	}

	if s := addSetup(perf.PackageInstallation.DurationSecs); s != nil {
		out.SetupOverhead.Cipd = &bqpb.CIPDOverhead{
			Duration: s,
		}
	}

	if s := addSetup(perf.NamedCachesInstall.DurationSecs); s != nil {
		out.SetupOverhead.NamedCache = &bqpb.NamedCacheOverhead{
			Duration: s,
		}
	}

	if s := addSetup(perf.IsolatedDownload.DurationSecs); s != nil {
		// TODO error handling
		out.Setup = overheadStats(&perf.IsolatedDownload)
		if out.Setup != nil {
			out.SetupOverhead.Cas = &bqpb.CASOverhead{
				Hot:      out.Setup.Hot,
				Cold:     out.Setup.Cold,
				Duration: out.Setup.Duration,
			}
		}
	}

	if setup > 0 {
		out.SetupOverhead.Duration = d(setup)
	}

	teardown := 0.
	addTeardown := func(x float64) *durationpb.Duration {
		if x <= 0. {
			return nil
		}
		if out.TeardownOverhead == nil {
			out.TeardownOverhead = &bqpb.TaskTeardownOverhead{}
		}
		teardown += x
		return d(x)
	}

	if t := addTeardown(perf.IsolatedUpload.DurationSecs); t != nil {
		out.Teardown = overheadStats(&perf.IsolatedUpload)
		if out.Teardown != nil {
			out.TeardownOverhead.Cas = &bqpb.CASOverhead{
				Hot:      out.Teardown.Hot,
				Cold:     out.Teardown.Cold,
				Duration: out.Teardown.Duration,
			}
		}
	}

	if t := addTeardown(perf.NamedCachesUninstall.DurationSecs); t != nil {
		out.TeardownOverhead.NamedCache = &bqpb.NamedCacheOverhead{
			Duration: t,
		}
	}

	if t := addTeardown(perf.Cleanup.DurationSecs); t != nil {
		out.TeardownOverhead.Cleanup = &bqpb.CleanupOverhead{
			Duration: t,
		}
	}

	if teardown > 0. {
		out.TeardownOverhead.Duration = d(teardown)
	}

	out.TotalOverhead = d(perf.BotOverheadSecs)
	out.OtherOverhead = d(perf.BotOverheadSecs - setup - teardown)
	return out
}

func taskResultSummary(res *model.TaskResultSummary, req *model.TaskRequest, perf *model.PerformanceStats) *bqpb.TaskResult {
	out := taskResultCommon(&res.TaskResultCommon)
	out.CreateTime = timestamppb.New(res.Created)
	out.TaskId = model.RequestKeyToTaskID(res.TaskRequestKey(), model.AsRequest)

	if res.TryNumber.IsSet() {
		out.RunId = model.RequestKeyToTaskID(res.TaskRequestKey(), model.AsRunResult)
		if res.DedupedFrom != "" {
			out.RunId = res.DedupedFrom
		}

	}
	out.ExitCode = int64(res.ExitCode.Get())
	out.DedupedFrom = res.DedupedFrom
	out.Request = taskRequest(req)

	out.State = bqpb.TaskState_TASK_STATE_INVALID
	if res.DedupedFrom != "" {
		out.State = bqpb.TaskState_DEDUPED
	} else if res.InternalFailure {
		out.State = bqpb.TaskState_RAN_INTERNAL_FAILURE
	} else if state, ok := taskStateMapping[res.State]; ok {
		out.State = state
	}
	category := out.State & 0xF0
	out.StateCategory = bqpb.TaskStateCategory(category)

	if res.TryNumber.IsSet() {
		out.TryNumber = int32(res.TryNumber.Get())
	}

	if res.CIPDPins.Server != "" {
		out.CipdPins = &bqpb.CIPDPins{}
		out.CipdPins.Server = res.CIPDPins.Server
		out.CipdPins.ClientPackage = clientPackage(&res.CIPDPins.ClientPackage)
		for _, p := range res.CIPDPins.Packages {
			bqp := clientPackage(&p)
			if bqp != nil {
				out.CipdPins.Packages = append(out.CipdPins.Packages, bqp)
			}
		}
	}

	if res.ResultDBInfo.Hostname != "" {
		out.ResultdbInfo = &bqpb.ResultDBInfo{
			Hostname:   res.ResultDBInfo.Hostname,
			Invocation: res.ResultDBInfo.Invocation,
		}
	}

	if res.CASOutputRoot.CASInstance != "" {
		out.CasOutputRoot = &bqpb.CASReference{
			CasInstance: res.CASOutputRoot.CASInstance,
			Digest: &bqpb.Digest{
				Hash:      res.CASOutputRoot.Digest.Hash,
				SizeBytes: res.CASOutputRoot.Digest.SizeBytes,
			},
		}
	}

	// BotOverheadSecs could have in theory been None in previous implementation
	// but I doubt it ever actually is.
	if perf != nil && perf.BotOverheadSecs > 0 {
		out.Performance = performanceStats(perf)
		out.Performance.CostUsd = float32(res.CostUSD)
	}

	return out
}

func taskResults(ctx context.Context, results []*model.TaskResultSummary) ([]*bqpb.TaskResult, error) {
	eg := new(errgroup.Group)
	eg.SetLimit(2)

	requests := make([]*model.TaskRequest, 0, len(results))
	stats := make([]*model.PerformanceStats, 0, len(results))
	statsIdx := make(map[string]int, len(results))

	k := func(rs *model.TaskResultSummary) string {
		return model.RequestKeyToTaskID(rs.TaskRequestKey(), model.AsRequest)
	}

	for _, rs := range results {
		if !rs.TryNumber.IsSet() {
			continue
		}
		reqKey := rs.TaskRequestKey()
		var err error
		if rs.DedupedFrom != "" {
			reqKey, err = model.TaskIDToRequestKey(ctx, rs.DedupedFrom)
			if err != nil {
				return nil, fmt.Errorf("Could not parse deduped key %s from %s: %w", rs.DedupedFrom, k(rs), err)
			}
		}
		// map taskId string to index of the PerformanceStats entity
		// we will be fetching which is associated with that task.
		statsIdx[k(rs)] = len(stats)
		// Use reqKey here because that will refer to dedupedKey of task
		stats = append(stats, &model.PerformanceStats{
			Key: model.PerformanceStatsKey(ctx, reqKey),
		})
	}

	logging.Infof(ctx, "Fetching %d performance stats", len(stats))
	eg.Go(func() error {
		err := datastore.Get(ctx, stats)
		if err != nil {
			return fmt.Errorf("Failed to fetch perf stats %w", err)
		}
		return nil
	})

	for _, rs := range results {
		requests = append(requests, &model.TaskRequest{
			Key: rs.TaskRequestKey(),
		})
	}
	logging.Infof(ctx, "Fetching %d results", len(requests))
	eg.Go(func() error {
		err := datastore.Get(ctx, requests)
		if err != nil {
			return fmt.Errorf("Failed to fetch requests %w", err)
		}
		return nil
	})

	if err := eg.Wait(); err != nil {
		return nil, err
	}

	bqr := make([]*bqpb.TaskResult, 0, len(results))
	for i, rs := range results {
		var perf *model.PerformanceStats
		if perfIdx, ok := statsIdx[k(rs)]; ok {
			perf = stats[perfIdx]
		}

		bqr = append(bqr, taskResultSummary(rs, requests[i], perf))
	}

	return bqr, nil
}

func clientPackage(clientPackage *model.CIPDPackage) *bqpb.CIPDPackage {
	if clientPackage.PackageName == "" {
		return nil
	}
	return &bqpb.CIPDPackage{
		PackageName: clientPackage.PackageName,
		DestPath:    clientPackage.Path,
		Version:     clientPackage.Version,
	}
}
