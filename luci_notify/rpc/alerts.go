// Copyright 2024 The LUCI Authors.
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

// Package rpc contains the RPC handlers for the LUCI Notify service.
package rpc

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"cloud.google.com/go/spanner"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/luci_notify/internal/resultdb"
	"go.chromium.org/luci/luci_notify/internal/sorbet"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/span"

	pb "go.chromium.org/luci/luci_notify/api/service/v1"
	"go.chromium.org/luci/luci_notify/internal/alerts"
	rdbpb "go.chromium.org/luci/resultdb/proto/v1"
)

type alertsServer struct {
	sc  sorbet.GenerateClient
	rdb *resultdb.Client
}

var _ pb.AlertsServer = &alertsServer{}

// NewAlertsServer creates a new server to handle Alerts requests.
func NewAlertsServer(sc sorbet.GenerateClient, rdb *resultdb.Client) *pb.DecoratedAlerts {
	return &pb.DecoratedAlerts{
		Prelude:  checkAllowedPrelude,
		Service:  &alertsServer{sc: sc, rdb: rdb},
		Postlude: gRPCifyAndLogPostlude,
	}
}

// toAlertProto converts an alerts.Alert value to a pb.Alert proto.
func toAlertProto(value *alerts.Alert) *pb.Alert {
	return &pb.Alert{
		Name:         fmt.Sprintf("alerts/%s", value.AlertKey),
		Bug:          value.Bug,
		GerritCl:     value.GerritCL,
		SilenceUntil: value.SilenceUntil,
		ModifyTime:   timestamppb.New(value.ModifyTime),
		Etag:         value.Etag(),
	}
}

// BatchGetAlerts gets a number of alerts by name.
func (*alertsServer) BatchGetAlerts(ctx context.Context, request *pb.BatchGetAlertsRequest) (*pb.BatchGetAlertsResponse, error) {
	keys := []string{}
	for i, name := range request.Names {
		key, err := parseAlertName(name)
		if err != nil {
			return nil, invalidArgumentError(errors.Annotate(err, "name[%v]", i).Err())
		}
		keys = append(keys, key)
	}
	alerts, err := alerts.ReadBatch(span.Single(ctx), keys)
	if err != nil {
		return nil, errors.Annotate(err, "reading alerts").Err()
	}
	response := &pb.BatchGetAlertsResponse{}
	for _, alert := range alerts {
		response.Alerts = append(response.Alerts, toAlertProto(alert))
	}
	return response, nil
}

// BatchUpdateAlerts updates a number of alerts in a single transaction.
// Note that although AIP-134 specifies that Update should not succeed if the entity does not exist,
// we consider every possible alert to already exist and we are only backing it with a sparse array.
func (*alertsServer) BatchUpdateAlerts(ctx context.Context, request *pb.BatchUpdateAlertsRequest) (*pb.BatchUpdateAlertsResponse, error) {
	hasWriteAccess, err := auth.IsMember(ctx, luciNotifyWriteAccessGroup)
	if err != nil {
		return nil, errors.Annotate(err, "checking write group membership").Err()
	}
	// TODO: Once alerts are moved to LUCI Notify from SOM we need to do tighter ACL checks here,
	// i.e. check that the user has some permission to the builder that the alert is for.
	if !hasWriteAccess {
		if auth.CurrentIdentity(ctx).Kind() == identity.Anonymous {
			return nil, permissionDeniedError(errors.New("please log in before updating alerts"))
		}
		return nil, permissionDeniedError(errors.New("you do not have permission to update alerts"))
	}

	response := &pb.BatchUpdateAlertsResponse{}
	keys := []string{}
	mutations := []*spanner.Mutation{}
	for i, r := range request.Requests {
		key, err := parseAlertName(r.Alert.Name)
		if err != nil {
			return nil, invalidArgumentError(errors.Annotate(err, "alerts[%v]: name", i).Err())
		}
		keys = append(keys, key)
		a := &alerts.Alert{
			AlertKey:     key,
			Bug:          r.Alert.Bug,
			GerritCL:     r.Alert.GerritCl,
			SilenceUntil: r.Alert.SilenceUntil,
		}
		m, err := alerts.Put(a)
		if err != nil {
			return nil, invalidArgumentError(errors.Annotate(err, "alerts[%v]", i).Err())
		}
		mutations = append(mutations, m)
		response.Alerts = append(response.Alerts, &pb.Alert{
			Name:         fmt.Sprintf("alerts/%s", a.AlertKey),
			Bug:          a.Bug,
			GerritCl:     a.GerritCL,
			SilenceUntil: a.SilenceUntil,
			Etag:         a.Etag(),
		})
	}

	ts, err := span.ReadWriteTransaction(ctx, func(ctx context.Context) error {
		currentAlerts, err := alerts.ReadBatch(ctx, keys)
		if err != nil {
			return errors.Annotate(err, "reading existing alert values").Err()
		}
		for i := 0; i < len(request.Requests); i++ {
			if request.Requests[i].Alert.Etag == "" {
				continue
			}
			if request.Requests[i].Alert.Etag != currentAlerts[i].Etag() {
				return abortedError(errors.New(fmt.Sprintf("etag does not match on alert[%v]", i)))
			}
		}
		span.BufferWrite(ctx, mutations...)
		return nil
	})
	if err != nil {
		return nil, errors.Annotate(err, "apply update alerts to spanner").Err()
	}

	for _, a := range response.Alerts {
		a.ModifyTime = timestamppb.New(ts)
	}
	return response, nil
}

var alertNameRE = regexp.MustCompile(`^alerts/(` + alerts.AlertKeyExpression + `)$`)

// parseAlertName parses an alert resource name into its constituent ID
// parts.
func parseAlertName(name string) (key string, err error) {
	if name == "" {
		return "", errors.Reason("must be specified").Err()
	}
	match := alertNameRE.FindStringSubmatch(name)
	if match == nil {
		return "", errors.Reason("expected format: %s", alertNameRE).Err()
	}
	return match[1], nil
}

// invalidArgumentError annotates err as having an invalid argument.
// The error message is shared with the requester as is.
//
// Note that this differs from FailedPrecondition. It indicates arguments
// that are problematic regardless of the state of the system
// (e.g., a malformed file name).
func invalidArgumentError(err error) error {
	return appstatus.Attachf(err, codes.InvalidArgument, "%s", err)
}

// permissionDeniedError annotates err as being denied (HTTP 403).
// The error message is shared with the requester as is.
func permissionDeniedError(err error) error {
	return appstatus.Attachf(err, codes.PermissionDenied, "%s", err)
}

// abortedError annotates err as being aborted.
// The error message is shared with the requester as is.
func abortedError(err error) error {
	return appstatus.Attachf(err, codes.Aborted, "%s", err)
}

// AnalyzeAlerts analyzes a group of alerts using Gemini.
func (s *alertsServer) AnalyzeAlerts(ctx context.Context, req *pb.AnalyzeAlertsRequest) (*pb.AnalyzeAlertsResponse, error) {
	// 1. Gather Alert Data
	alertNames := req.GetAlerts()
	alertKeys := make([]string, len(alertNames))
	for i, alert := range alertNames {
		key, err := parseAlertName(alert.Name)
		if err != nil {
			return nil, invalidArgumentError(errors.Annotate(err, "alert_names[%v]", i).Err())
		}
		alertKeys = append(alertKeys, key)
	}

	title, err := generateTitle(ctx, s.sc, req.GetAlerts())
	if err != nil {
		return nil, errors.Annotate(err, "generateTitle").Err()
	}

	summary, err := generateSummary(ctx, s.sc, s.rdb, req.Alerts)
	if err != nil {
		return nil, errors.Annotate(err, "generateSummary").Err()
	}

	// 5. Construct Response
	resp := &pb.AnalyzeAlertsResponse{
		Title:   title,
		Summary: summary,
	}

	return resp, nil
}

func generateTitle(ctx context.Context, sc sorbet.GenerateClient, alerts []*pb.AnalyzeAlertEntry) (string, error) {
	prompt := "Suggest a concise title for a group of alerts consisting of the following alerts. Give a single title only.  Use 50 characters or less. Reply in plain text only.\n\n"
	for _, alert := range alerts {
		prompt += fmt.Sprintf("Alert ID: %s\n", alert.Name)
	}

	geminiResponse, err := sc.Generate(ctx, prompt)
	if err != nil {
		logging.Errorf(ctx, "Failed to generate text from Sorbet: %v", err)
		return "", err
	}

	if geminiResponse.BlockReason != "" {
		return "", errors.New(geminiResponse.BlockReason) // Handle blocked response
	}
	return geminiResponse.Candidate, nil
}

func generateSummary(ctx context.Context, sc sorbet.GenerateClient, rdb *resultdb.Client, alerts []*pb.AnalyzeAlertEntry) (string, error) {
	logs := []string{}
	for _, alert := range alerts {
		log, err := alertToLog(ctx, rdb, alert)
		if err != nil {
			logging.Warningf(ctx, "Error getting log: %v", err)
			continue
		}
		if log != "" {
			logs = append(logs, log)
		}
		if len(logs) >= 3 {
			break
		}
	}

	prompt := `You are an assistant to an experienced engineer attempting to triage, investigate, debug and resolve failures in a large codebase.
	The data provided will all be related to what the engineer considers to be failures coming from a single root cause.  Suggest any information
	from the data that may suggest the cause of the problem so that the engineer can act on it.  Be as concise as possible, but format the response
	for maximum readability. Omit any information that is not likely to be immediately helpful to the engineer.`

	if len(logs) > 0 {
		prompt += `Include the single most relevant block of test log, limited to 5 lines of test log output.`
	}
	prompt += `End with a disclaimer that the response is AI generated and may be incorrect.	Reply in markdown.

	The format of an alert id is project/bucket/builder/step/test variant hash/test id

	The test variant is the configuration that a test was executed in, e.g. platform=mac,os=macos-12`

	for _, alert := range alerts {
		prompt += fmt.Sprintf("Alert ID: %s\n", alert.Name)
	}

	if len(logs) > 0 {
		prompt += "Here are some logs for the failures:\n\n"
		for _, log := range logs {
			prompt += "======= BEGIN LOG ========\n" + log + "\n======= END LOG ========\n\n"
		}
	}

	fmt.Printf("\n\nprompt: %s\n\n", prompt)
	geminiResponse, err := sc.Generate(ctx, prompt)
	if err != nil {
		logging.Errorf(ctx, "Failed to generate text from Sorbet: %v", err)
		return "", err
	}

	if geminiResponse.BlockReason != "" {
		return "", errors.New(geminiResponse.BlockReason) // Handle blocked response
	}
	return geminiResponse.Candidate, nil
}

func alertToLog(ctx context.Context, rdb *resultdb.Client, alert *pb.AnalyzeAlertEntry) (string, error) {
	key, err := parseAlertName(alert.Name)
	if err != nil {
		return "", errors.Annotate(err, "alertToLog").Err()
	}
	parts, err := alertKeyToParts(key)
	req := &rdbpb.QueryTestResultsRequest{
		Invocations: []string{fmt.Sprintf("invocations/build-%v", alert.LatestBuildId)},
		Predicate: &rdbpb.TestResultPredicate{
			TestIdRegexp: parts.testId,
		},
		ReadMask: &fieldmaskpb.FieldMask{
			Paths: []string{"summary_html", "failure_reason", "variant_hash"},
		},
	}
	resp, err := rdb.QueryTestResults(ctx, req)
	if err != nil {
		return "", errors.Annotate(err, "querying run test verdicts").Err()
	}
	for _, result := range resp.TestResults {
		if result.VariantHash == parts.variantHash {
			fmt.Printf("trying to extract log.")
			return extractLogFromResult(ctx, rdb, result)
		}
	}
	// No log found, ignore.
	return "", nil
}

type alertParts struct {
	project     string
	bucket      string
	builder     string
	step        string
	variantHash string
	testId      string
}

func alertKeyToParts(key string) (*alertParts, error) {
	decoded, err := url.PathUnescape(key)
	if err != nil {
		return nil, errors.Annotate(err, "alertKeyToParts").Err()
	}

	bits := strings.SplitN(decoded, "/", 6)
	parts := alertParts{}
	if len(bits) > 0 {
		parts.project = bits[0]
	}
	if len(bits) > 1 {
		parts.bucket = bits[1]
	}
	if len(bits) > 2 {
		parts.builder = bits[2]
	}
	if len(bits) > 3 {
		parts.step = bits[3]
	}
	if len(bits) > 4 {
		parts.variantHash = bits[4]
	}
	if len(bits) > 5 {
		parts.testId = bits[5]
	}
	return &parts, nil
}

var referencedArtifactExp = regexp.MustCompile(`<text-artifact\s+artifact-id="([^"]+)"\s*/>`)

func extractLogFromResult(ctx context.Context, rdb *resultdb.Client, result *rdbpb.TestResult) (string, error) {
	fmt.Printf("%v", result)
	// if result.FailureReason != nil && result.FailureReason.PrimaryErrorMessage != "" {
	// 	return result.FailureReason.PrimaryErrorMessage, nil
	// }
	if result.SummaryHtml != "" {
		// FIXME: Maybe retrieve artifact here.
		match := referencedArtifactExp.FindStringSubmatch(result.SummaryHtml)
		if match == nil {
			return result.SummaryHtml, nil
		}
		return getTestArtifactContent(ctx, rdb, result, match[1])
	}
	return "", nil
}

func getTestArtifactContent(ctx context.Context, rdb *resultdb.Client, result *rdbpb.TestResult, artifactId string) (string, error) {
	artifactName := fmt.Sprintf("%s/artifacts/%s", result.Name, artifactId)
	req := &rdbpb.GetArtifactRequest{
		Name: artifactName,
	}
	artifact, err := rdb.GetArtifact(ctx, req)
	if err != nil {
		return "", errors.Annotate(err, "getting artifact").Err()
	}

	resp, err := http.Get(artifact.FetchUrl)
	if err != nil {
		return "", errors.Annotate(err, "fetching artifact content").Err()
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", errors.Annotate(err, "reading artifact content").Err()
	}

	return string(body), nil
}
