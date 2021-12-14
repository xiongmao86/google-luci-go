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

package buildbucket

import (
	"strconv"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/cv/api/recipe/v1"
)

func parseProperties(b *bbpb.Build) (*recipe.Output, bool, error) {
	var transientFailure bool
	props := b.GetOutput().GetProperties()
	if props == nil {
		return nil, false, nil
	}

	errs := errors.NewMultiError()

	ret := &recipe.Output{}
	ret.Retry = recipe.Output_OUTPUT_RETRY_UNSPECIFIED
	if dnr, dnrPropertySet := props.GetFields()["do_not_retry"]; dnrPropertySet {
		switch v, ok := dnr.GetKind().(*structpb.Value_BoolValue); {
		case !ok:
			// The field is set to something other than a boolean.
			errs = append(errs, errors.Reason("bad value for field do_not_retry: %+v", dnr).Err())
		case v.BoolValue:
			ret.Retry = recipe.Output_OUTPUT_RETRY_DENIED
		default:
			ret.Retry = recipe.Output_OUTPUT_RETRY_ALLOWED
		}
	}

	if failureType := props.GetFields()["failure_type"]; failureType.GetStringValue() == transientFailureType {
		transientFailure = true
	}

	if triggeredBuilds, ok := props.GetFields()["triggered_build_ids"]; ok {
		if _, ok := triggeredBuilds.GetKind().(*structpb.Value_ListValue); ok {
			for _, v := range triggeredBuilds.GetListValue().GetValues() {
				// These are encoded as string to avoid loss of precision (structpb encodes numeric values as float64).
				intVal, err := strconv.ParseInt(v.GetStringValue(), 10, 64)
				if err != nil {
					errs = append(errs, errors.Annotate(err, "parsing triggered_build_ids").Err())
					continue
				}
				ret.TriggeredBuildIds = append(ret.TriggeredBuildIds, intVal)
			}
		} else {
			errs = append(errs, errors.Reason("bad value for field triggered_build_ids: %+v", triggeredBuilds).Err())
		}
	}

	if outputVal, ok := props.GetFields()["$recipe_engine/cq/output"]; ok {
		var err error
		var parsedOutput []byte
		temp := &recipe.Output{}

		if parsedOutput, err = protojson.Marshal(outputVal); err == nil {
			if err = protojson.Unmarshal(parsedOutput, temp); err == nil {
				if temp.Retry != recipe.Output_OUTPUT_RETRY_UNSPECIFIED {
					ret.Retry = temp.Retry
				}
				if len(temp.Reuse) != 0 {
					ret.Reuse = temp.Reuse
				}
				if len(temp.TriggeredBuildIds) != 0 {
					ret.TriggeredBuildIds = temp.TriggeredBuildIds
				}
			}
		}
		if err != nil {
			errs = append(errs, errors.Annotate(err, "parsing property $recipe_engine/cq/output").Err())
		}
	}
	return ret, transientFailure, errs.AsError()
}
