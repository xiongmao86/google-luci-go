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
	"context"
	"strconv"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/config/validation"

	"go.chromium.org/luci/cv/api/recipe/v1"
)

type parsingResult struct {
	// parsedOutput is the protobuf with the details of the build's output.
	// See https://pkg.go.dev/go.chromium.org/luci/cv/api/recipe/v1#Output documentation.
	parsedOutput *recipe.Output

	// isTransFailure indicates that based on the properties, the build's
	// failure should be treated as transient.
	isTransFailure bool

	// valueErrors will contain any parsing-related errors.
	// use validation.SeverityTag to check if any of them are blocking.
	valueErrors errors.MultiError
}

const transientFailureType = "TRANSIENT_FAILURE"

func ParseBuildResult(ctx context.Context, b *bbpb.Build) *parsingResult {
	rop := &parsingResult{}
	vc := validation.Context{Context: ctx}
	defer func() {
		if errs := vc.Finalize(); errs != nil {
			for _, err := range errs.(*validation.Error).Errors {
				if err != nil {
					rop.valueErrors = append(rop.valueErrors, err)
				}
			}
		}
	}()

	props := b.GetOutput().GetProperties()
	if props == nil {
		return rop
	}

	rop.parsedOutput = &recipe.Output{}
	if outputVal, ok := props.GetFields()["$recipe_engine/cq/output"]; ok {
		vc.Enter("parsing modern recipe output")
		if parsedOutput, err := protojson.Marshal(outputVal); err != nil {
			vc.Warning(err)
		} else if err := protojson.Unmarshal(parsedOutput, rop.parsedOutput); err != nil {
			vc.Warning(err)
		}
		vc.Exit()
	}

	if dnr, dnrPropertySet := props.GetFields()["do_not_retry"]; dnrPropertySet {
		vc.Enter("parsing legacy property do_not_retry")
		switch v, ok := dnr.GetKind().(*structpb.Value_BoolValue); {
		case !ok:
			// The field is set to something other than a boolean.
			vc.Warningf("bad value for field do_not_retry: %+v", dnr)
		case rop.parsedOutput.Retry != recipe.Output_OUTPUT_RETRY_UNSPECIFIED:
			// if it has been set by the protobuf field, do not change it.
		case v.BoolValue:
			rop.parsedOutput.Retry = recipe.Output_OUTPUT_RETRY_DENIED
		default:
			rop.parsedOutput.Retry = recipe.Output_OUTPUT_RETRY_ALLOWED
		}
		vc.Exit()
	}

	if failureType := props.GetFields()["failure_type"]; failureType.GetStringValue() == transientFailureType {
		rop.isTransFailure = true
	}

	if triggeredBuilds, ok := props.GetFields()["triggered_build_ids"]; ok && len(rop.parsedOutput.TriggeredBuildIds) == 0 {
		vc.Enter("parsing legacy property triggered_build_ids")
		if _, ok := triggeredBuilds.GetKind().(*structpb.Value_ListValue); ok {
			for _, v := range triggeredBuilds.GetListValue().GetValues() {
				// Support both str and int values for robustness.
				switch v := v.GetKind().(type) {
				case *structpb.Value_NumberValue:
					rop.parsedOutput.TriggeredBuildIds = append(rop.parsedOutput.TriggeredBuildIds, int64(v.NumberValue))
				case *structpb.Value_StringValue:
					// These may be encoded as string to avoid loss of precision
					// (structpb encodes numeric values as float64).
					intVal, err := strconv.ParseInt(v.StringValue, 10, 64)
					if err != nil {
						vc.Warningf("unable to parse %q as a build_id", v.StringValue)
						continue
					}
					rop.parsedOutput.TriggeredBuildIds = append(rop.parsedOutput.TriggeredBuildIds, intVal)
				default:
					vc.Warningf("value of unexpected type %+v", v)
				}
			}
		} else {
			vc.Warningf("expected a list value instead of %+v", triggeredBuilds)
		}
		vc.Exit()
	}
	return rop
}
