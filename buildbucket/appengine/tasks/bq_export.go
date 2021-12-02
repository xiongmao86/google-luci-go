// Copyright 2021 The LUCI Authors.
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

	"cloud.google.com/go/bigquery"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/bq"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	ds "go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/gae/service/info"

	"go.chromium.org/luci/buildbucket/appengine/model"
	taskdefs "go.chromium.org/luci/buildbucket/appengine/tasks/defs"
	pb "go.chromium.org/luci/buildbucket/proto"
)

// HandleBqExport exports a single Build to BigQuery.
//
// Will return a transient.Tag'd error in case this export process needs
// to be retried.
func HandleBqExport(ctx context.Context, payload proto.Message) error {
	task := payload.(*taskdefs.ExportBigQuery)
	if task.BuildId == 0 {
		return errors.New("invalid build ID 0")
	}

	ctx = logging.SetField(ctx, "build_id", task.BuildId)

	bqClient, err := bigquery.NewClient(ctx, info.TrimmedAppID(ctx))
	if err != nil {
		logging.Errorf(ctx, "constructing bigquery Client: %s", err)
		return errors.Annotate(err, "could not initialize BQ client").Tag(transient.Tag).Err()
	}
	// TODO(iannucci): ensure && apply schema to target table here.
	// TODO(iannucci): support targeting customer-supplied tables in addition to
	//    internal table.
	u := bq.NewUploader(ctx, bqClient, `raw`, `completed_builds`)

	bld := model.Build{ID: task.BuildId}
	switch err := ds.Get(ctx, bld); {
	case err == ds.ErrNoSuchEntity:
		logging.Errorf(ctx, "%s (terminal)", err)
		return nil // "should" never happen; return nil to not retry.

	case err != nil:
		logging.Warningf(ctx, "%s (transient)", err)
		return transient.Tag.Apply(err)
	}

	ctx = logging.SetField(ctx, "builder_id", bld.BuilderID)

	bldPb, err := bld.ToProto(ctx, model.NoopBuildMask)
	if err != nil {
		// ToProto tags transient errors correctly; just log here.
		isTransient := transient.Tag.In(err)
		logFn := logging.Warningf
		tail := "transient"
		if !isTransient {
			logFn = logging.Errorf
			tail = "terminal"
		}
		logFn(ctx, "loading full Proto: %s (%s)", err, tail)
		return err
	}

	clearNonExportableFields(bldPb)

	err = u.Put(ctx, bq.Row{
		Message:  bldPb,
		InsertID: fmt.Sprint(task.BuildId),
	})
	if err != nil {
		logging.Errorf(ctx, "exporting BQ: %s (transient)", err)
		return errors.Annotate(err, "exporting BQ").Tag(transient.Tag).Err()
	}

	return nil
}

func clearNonExportableFields(bldPb *pb.Build) {
	bldPb.Infra.Buildbucket.Hostname = ""
	for _, step := range bldPb.Steps {
		step.SummaryMarkdown = ""
		for _, log := range step.Logs {
			name := log.Name
			proto.Reset(log)
			log.Name = name
		}
	}
}
