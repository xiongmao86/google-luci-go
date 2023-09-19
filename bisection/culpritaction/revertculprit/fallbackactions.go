// Copyright 2022 The LUCI Authors.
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

package revertculprit

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"text/template"

	"go.chromium.org/luci/bisection/internal/gerrit"
	"go.chromium.org/luci/bisection/internal/rotationproxy"
	"go.chromium.org/luci/bisection/model"
	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/bisection/util"
	"go.chromium.org/luci/bisection/util/datastoreutil"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	gerritpb "go.chromium.org/luci/common/proto/gerrit"
	"go.chromium.org/luci/gae/service/datastore"
)

func commentSupportOnExistingRevert(ctx context.Context, gerritClient *gerrit.Client,
	culpritModel *model.Suspect, revert *gerritpb.ChangeInfo) error {
	lbOwned, err := gerrit.IsOwnedByLUCIBisection(ctx, revert)
	if err != nil {
		return errors.Annotate(err,
			"failed handling existing revert when finding owner").Err()
	}

	if lbOwned {
		// Revert is owned by LUCI Bisection - no further action required
		saveInactionReason(ctx, culpritModel, pb.CulpritInactionReason_REVERT_OWNED_BY_BISECTION)
		return nil
	}

	// Revert is not owned by LUCI Bisection
	lbCommented, err := gerrit.HasLUCIBisectionComment(ctx, revert)
	if err != nil {
		return errors.Annotate(err,
			"failed handling existing revert when checking for pre-existing comment").Err()
	}

	if lbCommented {
		// Revert already has a comment by LUCI Bisection - no further action
		// required
		saveInactionReason(ctx, culpritModel, pb.CulpritInactionReason_REVERT_HAS_COMMENT)
		return nil
	}
	var message string
	switch culpritModel.AnalysisType {
	case pb.AnalysisType_COMPILE_FAILURE_ANALYSIS:
		message, err = compileFailureComment(ctx, culpritModel, "", "supportComment")
		if err != nil {
			return errors.Annotate(err, "generate compile failure support comment").Err()
		}
	case pb.AnalysisType_TEST_FAILURE_ANALYSIS:
		message, err = testFailureComment(ctx, culpritModel, "", "supportComment")
		if err != nil {
			return errors.Annotate(err, "generate test failure support comment").Err()
		}
	}
	_, err = gerritClient.AddComment(ctx, revert, message)
	if err != nil {
		return errors.Annotate(err,
			"error when adding supporting comment to existing revert").Err()
	}

	// Update tsmon metrics
	err = updateCulpritActionCounter(ctx, culpritModel, ActionTypeCommentRevert)
	if err != nil {
		logging.Errorf(ctx, errors.Annotate(err, "updateCulpritActionCounter").Err().Error())
	}

	// Update culprit for the supporting comment action
	err = datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		e := datastore.Get(ctx, culpritModel)
		if e != nil {
			return e
		}

		// set the flag to record the revert has a supporting comment from LUCI Bisection
		culpritModel.HasSupportRevertComment = true
		culpritModel.SupportRevertCommentTime = clock.Now(ctx)

		return datastore.Put(ctx, culpritModel)
	}, nil)

	if err != nil {
		return errors.Annotate(err,
			"couldn't update suspect details when commenting support for existing revert").Err()
	}
	return nil
}

// commentReasonOnCulprit adds a comment from LUCI Bisection on a culprit CL
// explaining why a revert was not automatically created
func commentReasonOnCulprit(ctx context.Context, gerritClient *gerrit.Client,
	culpritModel *model.Suspect, culprit *gerritpb.ChangeInfo, reason string) error {
	logging.Debugf(ctx, "commenting on culprit %s~%d; a revert could not be"+
		" created because %s", culprit.Project, culprit.Number, reason)

	lbCommented, err := gerrit.HasLUCIBisectionComment(ctx, culprit)
	if err != nil {
		return errors.Annotate(err,
			"failed handling failed revert creation when checking for pre-existing comment").Err()
	}

	if lbCommented {
		// Culprit already has a comment by LUCI Bisection - no further action
		// required
		saveInactionReason(ctx, culpritModel, pb.CulpritInactionReason_CULPRIT_HAS_COMMENT)
		return nil
	}

	var message string
	switch culpritModel.AnalysisType {
	case pb.AnalysisType_COMPILE_FAILURE_ANALYSIS:
		message, err = compileFailureComment(ctx, culpritModel, reason, "blameComment")
		if err != nil {
			return errors.Annotate(err, "generate compile failure blame comment").Err()
		}
	case pb.AnalysisType_TEST_FAILURE_ANALYSIS:
		message, err = testFailureComment(ctx, culpritModel, reason, "blameComment")
		if err != nil {
			return errors.Annotate(err, "generate compile failure blame comment").Err()
		}
	}

	_, err = gerritClient.AddComment(ctx, culprit, message)
	if err != nil {
		return errors.Annotate(err, "error when commenting on culprit").Err()
	}

	// Update tsmon metrics
	err = updateCulpritActionCounter(ctx, culpritModel, ActionTypeCommentCulprit)
	if err != nil {
		logging.Errorf(ctx, errors.Annotate(err, "updateCulpritActionCounter").Err().Error())
	}

	// Update culprit for the comment action
	err = datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		e := datastore.Get(ctx, culpritModel)
		if e != nil {
			return e
		}

		// set the flag to note that the culprit has a comment from LUCI Bisection
		culpritModel.HasCulpritComment = true
		culpritModel.CulpritCommentTime = clock.Now(ctx)

		return datastore.Put(ctx, culpritModel)
	}, nil)

	if err != nil {
		return errors.Annotate(err,
			"couldn't update suspect details when commenting on the culprit").Err()
	}
	return nil
}

var compileCommentTemplate = template.Must(template.New("").Parse(
	`
{{define "basic"}}
{{if .Reason}}
A revert for this change was not created because {{.Reason}}.
{{end}}
Sample failed build: {{.BuildURL}}

If this is a false positive, please report it at {{.BugURL}}
{{- end}}

{{define "supportComment" -}}
LUCI Bisection recommends submitting this revert because it has confirmed the target of this revert is the culprit of a build failure. See the analysis: {{.AnalysisURL}}
 {{- template "basic" . -}}
{{end}}

{{define "blameComment" -}}
LUCI Bisection has identified this change as the culprit of a build failure. See the analysis: {{.AnalysisURL}}
{{- template "basic" . -}}
{{end}}
	`))

func compileFailureComment(ctx context.Context, suspect *model.Suspect, reason, templateName string) (string, error) {
	bbid, err := datastoreutil.GetAssociatedBuildID(ctx, suspect)
	if err != nil {
		return "", err
	}
	analysisURL := util.ConstructAnalysisURL(ctx, bbid)
	buildURL := util.ConstructBuildURL(ctx, bbid)
	bugURL := util.ConstructLUCIBisectionBugURL(ctx, analysisURL, suspect.ReviewUrl)
	var b bytes.Buffer
	err = compileCommentTemplate.ExecuteTemplate(&b, templateName, map[string]any{
		"AnalysisURL": analysisURL,
		"BugURL":      bugURL,
		"BuildURL":    buildURL,
		"Reason":      reason,
	})
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

var testCommentTemplate = template.Must(template.New("").Parse(
	`
{{ define "basic"}}
Affected test(s): {{.TestLinks}}.
Sample build with failed test: {{.BuildURL}}

If this is a false positive, please report it at {{.BugURL}}
{{- end}}

{{ define "supportComment" -}}
LUCI Bisection recommends submitting this revert because it has confirmed the target of this revert is the cause of a test failure.
{{ template "basic" . -}}
{{end}}

{{ define "blameComment" -}}
LUCI Bisection has identified this change as the cause of a test failure.
{{ template "basic" . -}}
{{end}}
	`))

func testFailureComment(ctx context.Context, suspect *model.Suspect, reason, templateName string) (string, error) {
	tfs, err := datastoreutil.FetchTestFailuresForSuspect(ctx, suspect)
	if err != nil {
		return "", errors.Annotate(err, "fetch test failure for suspect").Err()
	}
	bbid, err := datastoreutil.GetAssociatedBuildID(ctx, suspect)
	if err != nil {
		return "", err
	}
	buildURL := util.ConstructBuildURL(ctx, bbid)
	testLinks := []string{}
	for i, tf := range tfs.NonDiverged() {
		testLinks = append(testLinks, fmt.Sprintf("(%d)[%s]", i+1, util.ConstructTestHistoryURL(tf.Project, tf.TestID, tf.VariantHash)))
	}
	bugURL := util.ConstructLUCIBisectionBuganizerURL(suspect.ReviewUrl, fmt.Sprintf("%d", tfs.Primary().AnalysisKey.IntID()))
	// TODO(beining@): add analysis URL when the bisection UI is ready.
	var b bytes.Buffer
	err = testCommentTemplate.ExecuteTemplate(&b, templateName, map[string]any{
		"TestLinks": strings.Join(testLinks, " "),
		"BugURL":    bugURL,
		"BuildURL":  buildURL,
		"Reason":    reason,
	})
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

// sendRevertForReview adds a comment from LUCI Bisection on a revert CL
// explaining why a revert was not automatically submitted.
func sendRevertForReview(ctx context.Context, gerritClient *gerrit.Client,
	culpritModel *model.Suspect, revert *gerritpb.ChangeInfo, reason string) error {
	logging.Debugf(ctx, "sending revert %s~%d for review because %s",
		revert.Project, revert.Number, reason)

	// Get on-call arborists
	reviewerEmails, err := rotationproxy.GetOnCallEmails(ctx,
		culpritModel.GitilesCommit.Project)
	if err != nil {
		return errors.Annotate(err, "failed getting reviewers for manual review").Err()
	}

	// For now, no accounts are additionally CC'd
	ccEmails := []string{}

	message := fmt.Sprintf("LUCI Bisection could not automatically"+
		" submit this revert because %s.", reason)
	_, err = gerritClient.SendForReview(ctx, revert, message,
		reviewerEmails, ccEmails)
	return err
}
