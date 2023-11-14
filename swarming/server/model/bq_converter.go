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
package model

import (
	"context"
	"sort"
	"time"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"
	bqpb "go.chromium.org/luci/swarming/proto/api"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func seconds(secs int64) *durationpb.Duration {
    return durationpb.New(time.Duration(secs) * time.Second)
}

func (tp *TaskProperties) ToBQProto() *bqpb.TaskProperties {
    inputPackages := make([]*bqpb.CIPDPackage, len(tp.CIPDInput.Packages))
    for _, pack := range tp.CIPDInput.Packages {
        inputPackages = append(inputPackages, &bqpb.CIPDPackage{
            PackageName: pack.PackageName,
            Version: pack.Version,
            DestPath: pack.Path,
        })
    }
    namedCaches := make([]*bqpb.NamedCacheEntry, len(tp.Caches))
    for _, cache := range tp.Caches {
        namedCaches = append(namedCaches, &bqpb.NamedCacheEntry{
            Name: cache.Name,
            DestPath: cache.Path,
        })
    }
    dimensions := make([]*bqpb.StringListPair, len(tp.Dimensions))
    // The original implementation inserts the keys in sorted order
    dimKeys := make([]string, len(tp.Dimensions))
    for key, _ := range tp.Dimensions {
        dimKeys = append(dimKeys, key)
    }
    sort.Strings(dimKeys)
    for _, key := range dimKeys {
        values := tp.Dimensions[key]
        // Does an inplace sort. But since this is taking place during bq export
        // we are not writing back to datastore, so this is fine.
        sort.Strings(values)
        slp := &bqpb.StringListPair{
            Key: key,
            Values: values,
        }
        dimensions = append(dimensions, slp);
    }
    env := make([]*bqpb.StringPair, len(tp.Env))
    // These keys are also sorted in the original implementation
    envKeys := make([]string, len(tp.Env))
    for key, _ := range tp.Env {
        envKeys = append(envKeys, key)
    }
    sort.Strings(envKeys)
    for _, key := range envKeys {
        env = append(env, &bqpb.StringPair{
            Key: key,
            Value: tp.Env[key],
        })
    }
    envPaths := make([]*bqpb.StringListPair, len(tp.EnvPrefixes))
    envPathsKeys := make([]string, len(tp.EnvPrefixes))
    for key, _ := range tp.EnvPrefixes {
        envPathsKeys = append(envPathsKeys, key)
    }
    sort.Strings(envPathsKeys)
    for _, key := range envPathsKeys {
        values := tp.EnvPrefixes[key]
        sort.Strings(values)
        envPaths = append(envPaths, &bqpb.StringListPair{
            Key: key,
            Values: values,
        })
    }
    out := &bqpb.TaskProperties{
        CipdInputs: inputPackages,
        NamedCaches: namedCaches,
        Command: tp.Command,
        RelativeCwd: tp.RelativeCwd,
        HasSecretBytes: tp.HasSecretBytes,
        Dimensions: dimensions,
        Env: env,
        EnvPaths: envPaths,
        ExecutionTimeout: seconds(tp.ExecutionTimeoutSecs),
        IoTimeout: seconds(tp.IOTimeoutSecs),
        GracePeriod: seconds(tp.GracePeriodSecs),
        Idempotent: tp.Idempotent,
        Outputs: tp.Outputs,
    }
    if &tp.CASInputRoot != nil {
        out.CasInputRoot = &bqpb.CASReference{
            CasInstance: tp.CASInputRoot.CASInstance,
            Digest: &bqpb.Digest{
                Hash: tp.CASInputRoot.Digest.Hash,
                SizeBytes: tp.CASInputRoot.Digest.SizeBytes,
            },
        }
    }
    if &tp.Containment != nil {
        ct := bqpb.Containment_NOT_SPECIFIED
        switch tp.Containment.ContainmentType {
        case NONE:
            ct = bqpb.Containment_NONE
        case AUTO:
            ct = bqpb.Containment_AUTO
        case JOB_OBJECT:
            ct = bqpb.Containment_AUTO
        }
        out.Containment = &bqpb.Containment{
            ContainmentType: ct,
        }
    }

    return out
}

func (ts *TaskSlice) ToBQProto() *bqpb.TaskSlice {
    // TODO(jonahhooper) implement properties_hash
    return &bqpb.TaskSlice{
        Properties: ts.Properties.ToBQProto(),
        Expiration: seconds(ts.ExpirationSecs),
        WaitForCapacity: ts.WaitForCapacity,
    }
}

func (tr *TaskRequest) ToBQProto(ctx context.Context, appendRootIDs bool) (*bqpb.TaskRequest, error) {
    slices := make([]*bqpb.TaskSlice, len(tr.TaskSlices))
    for _, slice := range tr.TaskSlices {
        slices = append(slices, slice.ToBQProto())
    }
    out := bqpb.TaskRequest{
        TaskSlices: slices,
        Priority: int32(tr.Priority),
        ServiceAccount: tr.ServiceAccount,
        CreateTime: timestamppb.New(tr.Created),
        Name: tr.Name,
        Tags: tr.Tags,
        User: tr.User,
        Authenticated: tr.Authenticated.Value(),
        Realm: tr.Realm,
        Resultdb: &bqpb.ResultDBCfg{
            Enable: tr.ResultDB.Enable,
        },
        TaskId: tr.TaskResultId(),
        PubsubNotification: &bqpb.PubSub{
            Topic: tr.PubSubTopic,
            Userdata: tr.PubSubUserData,
        },
        BotPingTolerance: seconds(tr.BotPingToleranceSecs),
    }

    // This weirdness is emulating legacy behaviour in python implementation
    // See https://source.chromium.org/chromium/infra/infra/+/main:luci/appengine/swarming/server/task_request.py;l=1418-1421;drc=6d2db5f88771c8a4b8297ddced618b2c0ae253f9
    // TODO(jonahhooper) Investigate whether this is actually necessary
    if tr.ParentTaskID.IsSet() {
        parent := tr.ParentTaskID.Get()
        out.ParentTaskId = parent[0:len(parent)-1] + "0"
        out.ParentRunId = parent
        if appendRootIDs {
            for true {
                key, err := TaskRequestKey(ctx, parent)
                if err != nil {
                    return nil, errors.Annotate(err, "Failed to create parent task key").Err()
                }
                parentReq := TaskRequest{Key: key}
                err = datastore.Get(ctx, &parentReq)
                if err != nil {
                    return nil, errors.Annotate(err, "Failed to fetch parent task").Err()
                }
                if parentReq.ParentTaskID.IsSet() {
                    parent = parentReq.ParentTaskID.Get()
                } else {
                    break
                }
            }
            out.RootTaskId = parent[0:len(parent)-1] + "0"
            out.RootRunId = parent
        }
    }

    return &out, nil
}
