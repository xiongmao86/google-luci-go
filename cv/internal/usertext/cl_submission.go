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

package usertext

import (
	"context"
	"fmt"
	"strings"

	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/run/eventpb"
)

func SFormatSubmissionSuccesses(currentlySubmitted common.CLIDs, allSubmitted, all []int64) (string, error) {
	var sb strings.Builder
	var err error
	switch len(currentlySubmitted) {
	case 0:
		sb.WriteString("No CLs were submitted successfully")
	case 1:
		_, err = fmt.Fprintf(&sb, "CL %d was submitted successfully", currentlySubmitted[0])
	default:
		_, err = fmt.Fprintf(&sb, "CLs %s were submitted successfully", listify(currentlySubmitted))
	}
	if err == nil {
		_, err = fmt.Fprintf(&sb, "\n%d out of %d pending", len(all)-len(allSubmitted), len(all))
	}
	return sb.String(), err
}

func StringifySubmissionFailureReason(ctx context.Context, sc *eventpb.SubmissionCompleted) string {
	var sb strings.Builder
	if sc.GetFailureReason() != nil {
		switch v := sc.GetFailureReason().(type) {
		case *eventpb.SubmissionCompleted_Timeout:
			return "Timeout"
		case *eventpb.SubmissionCompleted_ClFailure:
			return "" // deprecated.
		case *eventpb.SubmissionCompleted_ClFailures:
			for i, f := range v.ClFailures.Failures {
				if _, err := fmt.Fprintf(&sb, "%d) '%s'\n", i, f.Message); err != nil {
					panic("impossible")
				}
			}
		}
	}
	if sc.GetClFailures() != nil {
		if msg, err := SFormatCLSubmissionFailures(ctx, sc.GetClFailures()); err != nil {
			sb.WriteString(msg)
		} else {
			logging.Errorf(ctx, "Could not format CLSubmissionFailures %s", err)
		}
	}
	return sb.String()
}

func listify(cls common.CLIDs) string {
	var sb strings.Builder
	for i, v := range cls {
		if i == len(cls)-1 && len(cls) > 1 {
			sb.WriteString(" and ")
		} else if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(fmt.Sprintf("%d", v))
	}
	sb.WriteString(" ")
	return sb.String()
}
