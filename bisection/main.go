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

// Package main implements the App Engine based HTTP server to handle request
// to LUCI Bisection
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/golang/protobuf/proto"
	// Store auth sessions in the datastore.
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/bisection/bqexporter"
	"go.chromium.org/luci/bisection/compilefailureanalysis/cancelanalysis"
	"go.chromium.org/luci/bisection/compilefailuredetection"
	"go.chromium.org/luci/bisection/culpritaction/revertculprit"
	"go.chromium.org/luci/bisection/culpritverification"
	"go.chromium.org/luci/bisection/internal/config"
	"go.chromium.org/luci/bisection/internal/lucianalysis"
	"go.chromium.org/luci/bisection/metrics"
	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/bisection/pubsub"
	"go.chromium.org/luci/bisection/server"
	"go.chromium.org/luci/bisection/testfailureanalysis/bisection"
	"go.chromium.org/luci/bisection/testfailuredetection"
	"go.chromium.org/luci/bisection/throttle"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/config/server/cfgmodule"
	"go.chromium.org/luci/grpc/prpc"
	luciserver "go.chromium.org/luci/server"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/openid"
	"go.chromium.org/luci/server/cron"
	"go.chromium.org/luci/server/gaeemulation"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/secrets"
	"go.chromium.org/luci/server/tq"
)

const (
	ACCESS_GROUP         = "luci-bisection-access"
	ACCESS_GROUP_FOR_BOT = "luci-bisection-bot-access"
)

func checkAPIAccess(ctx context.Context, methodName string, req proto.Message) (context.Context, error) {
	switch yes, err := auth.IsMember(ctx, ACCESS_GROUP); {
	case err != nil:
		return nil, status.Errorf(codes.Internal, "error when checking group membership")
	case !yes:
		return nil, status.Errorf(codes.PermissionDenied, "%s does not have access to method %s of GoFindit", auth.CurrentIdentity(ctx), methodName)
	default:
		return ctx, nil
	}
}

func checkBotAPIAccess(ctx context.Context, methodName string, req proto.Message) (context.Context, error) {
	switch yes, err := auth.IsMember(ctx, ACCESS_GROUP_FOR_BOT); {
	case err != nil:
		return nil, status.Errorf(codes.Internal, "error when checking group membership for bot")
	case !yes:
		return nil, status.Errorf(codes.PermissionDenied, "%s does not have access to method %s of GoFindit", auth.CurrentIdentity(ctx), methodName)
	default:
		return ctx, nil
	}
}

func main() {
	modules := []module.Module{
		cfgmodule.NewModuleFromFlags(),
		cron.NewModuleFromFlags(),
		gaeemulation.NewModuleFromFlags(),
		secrets.NewModuleFromFlags(),
		tq.NewModuleFromFlags(),
	}
	luciAnalysisProject := ""
	flag.StringVar(
		&luciAnalysisProject, "luci-analysis-project", luciAnalysisProject, `the GCP project id of LUCI analysis.`,
	)
	uiRedirectURL := "luci-milo-dev.appspot.com/ui/bisection"
	flag.StringVar(
		&uiRedirectURL, "ui-redirect-url", uiRedirectURL, `the redirect url for the frontend.`,
	)

	luciserver.Main(nil, modules, func(srv *luciserver.Server) error {
		// Redirect the frontend to Milo.
		srv.Routes.NotFound(nil, func(ctx *router.Context) {
			url := fmt.Sprintf("https://%s%s", uiRedirectURL, ctx.Request.URL.Path)
			http.Redirect(ctx.Writer, ctx.Request, url, http.StatusFound)
		})

		// Pubsub handler
		pubsubMwc := router.NewMiddlewareChain(
			auth.Authenticate(&openid.GoogleIDTokenAuthMethod{
				AudienceCheck: openid.AudienceMatchesHost,
			}),
		)
		pusherID := identity.Identity(fmt.Sprintf("user:buildbucket-pubsub@%s.iam.gserviceaccount.com", srv.Options.CloudProject))

		srv.Routes.POST("/_ah/push-handlers/buildbucket", pubsubMwc, func(ctx *router.Context) {
			if got := auth.CurrentIdentity(ctx.Request.Context()); got != pusherID {
				logging.Errorf(ctx.Request.Context(), "Expecting ID token of %q, got %q", pusherID, got)
				ctx.Writer.WriteHeader(http.StatusForbidden)
			} else {
				pubsub.BuildbucketPubSubHandler(ctx)
			}
		})
		pg := &LUCIAnalysisProject{
			DefaultProject: luciAnalysisProject,
		}
		ac, err := lucianalysis.NewClient(srv.Context, srv.Options.CloudProject, pg.Project)
		if err != nil {
			return errors.Annotate(err, "creating analysis client").Err()
		}

		srv.Routes.GET("/test", nil, func(ctx *router.Context) {
			// groupByOverlappingRegressionRangefunc(ctx.Request.Context(), ac)
			// groupByOverlappingRegressionRangeAndPrefix(ctx.Request.Context(), ac)
			groupByOverlappingRegressionRangeIncludeFlaky(ctx.Request.Context(), ac)
		})

		// Installs gRPC service.
		pb.RegisterAnalysesServer(srv, &pb.DecoratedAnalyses{
			Service: &server.AnalysesServer{
				AnalysisClient: ac,
			},
			Prelude: checkAPIAccess,
		})

		// Installs gRPC service to communicate with recipes
		pb.RegisterBotUpdatesServer(srv, &pb.DecoratedBotUpdates{
			Service: &server.BotUpdatesServer{},
			Prelude: checkBotAPIAccess,
		})

		// Register pPRC servers.
		srv.ConfigurePRPC(func(s *prpc.Server) {
			// Allow cross-origin calls.
			s.AccessControl = prpc.AllowOriginAll
		})

		// GAE crons
		cron.RegisterHandler("update-config", config.UpdateProjects)
		cron.RegisterHandler("collect-global-metrics", metrics.CollectGlobalMetrics)
		cron.RegisterHandler("throttle-bisection", throttle.CronHandler)
		cron.RegisterHandler("export-test-analyses", bqexporter.ExportTestAnalyses)
		cron.RegisterHandler("ensure-views", bqexporter.EnsureViews)

		// Task queues
		compilefailuredetection.RegisterTaskClass()
		if err := revertculprit.RegisterTaskClass(srv, pg.Project); err != nil {
			return errors.Annotate(err, "register revert culprit").Err()
		}
		cancelanalysis.RegisterTaskClass()
		culpritverification.RegisterTaskClass()
		if err := testfailuredetection.RegisterTaskClass(srv, pg.Project); err != nil {
			return errors.Annotate(err, "register test failure detection").Err()
		}
		if err := bisection.RegisterTaskClass(srv, pg.Project); err != nil {
			return errors.Annotate(err, "register test failure bisector").Err()
		}

		return nil
	})
}

type LUCIAnalysisProject struct {
	DefaultProject string
}

// Project return LUCI Analysis project given a LUCI Project.
// In normal cases, it will just check the app.yaml for the LUCI Analysis project.
// However, for the case of Chrome, where we don't have dev data, we need to
// query from LUCI Analysis prod instead.
func (pg *LUCIAnalysisProject) Project(luciProject string) string {
	// TODO (nqmtuan): Remove this when we finish testing Chrome.
	if luciProject == "chrome" {
		return "luci-analysis"
	}
	return pg.DefaultProject
}

func groupByOverlappingRegressionRangefunc(c context.Context, ac *lucianalysis.Client) {

	// query 30 day failures
	rows, err := ac.ReadFailures(c)
	if err != nil {
		logging.Errorf(c, "read failure %v", err)
		return
	}
	logging.Infof(c, "raw groups %d", len(rows))
	// make groups
	grouped := make([]bool, len(rows))
	groups := [][]*lucianalysis.FailureRow{}
	overlapss := [][]float64{}
	for i, _ := range rows {
		if grouped[i] {
			continue
		}
		// not grouped
		group := []*lucianalysis.FailureRow{rows[i]}
		overlaps := []float64{0}
		for j := i + 1; j < len(rows); j++ {
			if grouped[j] {
				continue
			}
			// overlap commits
			overlap := testfailuredetection.RegressionRangeOverlap(
				rows[i].NominalLower.Int64, rows[i].NominalUpper.Int64, rows[j].NominalLower.Int64, rows[j].NominalUpper.Int64)
			if overlap > 0.4 {
				// group this
				grouped[j] = true
				group = append(group, rows[j])
				overlaps = append(overlaps, overlap)
			}
		}
		groups = append(groups, group)
		overlapss = append(overlapss, overlaps)
	}
	logging.Infof(c, "after groups %d", len(groups))
	// print logs
	// for _, g := range groups {
	// 	logging.Infof(c, "----------------------------------new groups ------------------------------------------------------")
	// 	for _, r := range g {
	// 		logging.Infof(c, "upper %d, lower %d", r.NominalLower.Int64, r.NominalUpper.Int64)
	// 		for _, t := range r.TestVariants {
	// 			logging.Infof(c, "%s %s %s", t.TestID, t.VariantHash, t.Variant)
	// 		}
	// 	}
	// }
	// write to file
	f, err := os.Create("groups.txt")
	if err != nil {
		fmt.Println(err)
		f.Close()
		return
	}
	for i, g := range groups {
		fmt.Fprintln(f, "----------------------------------new groups ------------------------------------------------------")
		for j, r := range g {
			fmt.Fprintf(f, "upper %d, lower %d overlap %f\n", r.NominalLower.Int64, r.NominalUpper.Int64, overlapss[i][j])
			for _, t := range r.TestVariants {
				fmt.Fprintf(f, "%s %s %s \n", t.TestID, t.VariantHash, t.Variant)
			}
		}
	}
	err = f.Close()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("file written successfully")
}

func groupByOverlappingRegressionRangeAndPrefix(c context.Context, ac *lucianalysis.Client) {
	// query 30 day failures
	rows, err := ac.ReadFailuresPrefix(c)
	if err != nil {
		logging.Errorf(c, "read failure %v", err)
		return
	}
	logging.Infof(c, "raw groups %d", len(rows))
	// make groups
	grouped := make([]bool, len(rows))
	groups := [][]*lucianalysis.FailureRowPrefix{}
	overlapss := [][]float64{}
	for i, _ := range rows {
		if grouped[i] {
			continue
		}
		// not grouped
		group := []*lucianalysis.FailureRowPrefix{rows[i]}
		overlaps := []float64{0}
		for j := i + 1; j < len(rows); j++ {
			if grouped[j] {
				continue
			}
			// Different prefix
			if rows[j].TestPrefix != rows[i].TestPrefix {
				continue
			}
			// overlap commits
			// overlap := testfailuredetection.RegressionRangeOverlap(
			// rows[i].NominalLower.Int64, rows[i].NominalUpper.Int64, rows[j].NominalLower.Int64, rows[j].NominalUpper.Int64)
			overlap := testfailuredetection.NumberOfOverlapCommit(
				rows[i].NominalLower.Int64, rows[i].NominalUpper.Int64, rows[j].NominalLower.Int64, rows[j].NominalUpper.Int64)
			overlapPercentage := math.Max(overlap/float64(rows[i].NominalUpper.Int64-rows[i].NominalLower.Int64), overlap/float64(rows[j].NominalUpper.Int64-rows[j].NominalLower.Int64))
			if overlapPercentage > 0.6 {
				// group this
				grouped[j] = true
				group = append(group, rows[j])
				overlaps = append(overlaps, overlapPercentage)
			}
		}
		groups = append(groups, group)
		overlapss = append(overlapss, overlaps)
	}
	logging.Infof(c, "after groups %d", len(groups))
	// print logs
	// for _, g := range groups {
	// 	logging.Infof(c, "----------------------------------new groups ------------------------------------------------------")
	// 	for _, r := range g {
	// 		logging.Infof(c, "upper %d, lower %d", r.NominalLower.Int64, r.NominalUpper.Int64)
	// 		for _, t := range r.TestVariants {
	// 			logging.Infof(c, "%s %s %s", t.TestID, t.VariantHash, t.Variant)
	// 		}
	// 	}
	// }
	// write to file
	f, err := os.Create("prefix_grouping.txt")
	if err != nil {
		fmt.Println(err)
		f.Close()
		return
	}
	for i, g := range groups {
		fmt.Fprintln(f, "----------------------------------new groups ------------------------------------------------------")
		for j, r := range g {
			fmt.Fprintf(f, "upper %d, lower %d overlap %f\n", r.NominalLower.Int64, r.NominalUpper.Int64, overlapss[i][j])
			for _, t := range r.TestVariants {
				fmt.Fprintf(f, "%s %s %s \n", t.TestID, t.VariantHash, t.Variant)
			}
		}
	}
	err = f.Close()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("file written successfully")
}

func groupByOverlappingRegressionRangeIncludeFlaky(c context.Context, ac *lucianalysis.Client) {
	// query 30 day failures
	rows, err := ac.ReadFailuresIncludeFlakyV2(c)
	if err != nil {
		logging.Errorf(c, "read failure %v", err)
		return
	}
	logging.Infof(c, "raw groups %d", len(rows))
	// make groups
	grouped := make([]bool, len(rows))
	groups := [][]*lucianalysis.FailureRowIncludeFlakyV2{}
	overlapss := [][]float64{}
	for i, _ := range rows {
		if grouped[i] {
			continue
		}
		// not grouped
		group := []*lucianalysis.FailureRowIncludeFlakyV2{rows[i]}
		overlaps := []float64{0}
		upper := rows[i].UpperBound99th.Int64
		lower := rows[i].LowerBound99th.Int64
		for j := i + 1; j < len(rows); j++ {
			if grouped[j] {
				continue
			}
			// overlap commits
			overlap := testfailuredetection.NumberOfOverlapCommit(
				lower, upper, rows[j].LowerBound99th.Int64, rows[j].UpperBound99th.Int64)
			overlapPercentage := math.Max(overlap/float64(upper-lower), overlap/float64(rows[j].UpperBound99th.Int64-rows[j].LowerBound99th.Int64))
			if overlapPercentage > 0.6 {
				// group this
				grouped[j] = true
				group = append(group, rows[j])
				overlaps = append(overlaps, overlapPercentage)
				// update upper and lower
				// upper = int64(math.Min(float64(upper), float64(rows[j].UpperBound99th.Int64)))
				// lower = int64(math.Max(float64(lower), float64(rows[j].LowerBound99th.Int64)))
			}
		}
		groups = append(groups, group)
		overlapss = append(overlapss, overlaps)
	}
	logging.Infof(c, "after groups %d", len(groups))
	// write to file
	f, err := os.Create("overlap_grouping_flaky.csv")
	if err != nil {
		fmt.Println(err)
		f.Close()
		return
	}
	//header := []string{"groupID,subGroupID,overlap,testID,VariantHash,Variant,currentVerdictFailureRate,previousVerdictFailureRate"}
	fmt.Fprintln(f, "groupID,99thLowrBound,99thUpperBound,overlap,testID,VariantHash,Variant,currentVerdictFailureRate,previousVerdictFailureRate")
	for i, g := range groups {
		//fmt.Fprintln(f, "----------------------------------new groups ------------------------------------------------------")
		for j, r := range g {
			//fmt.Fprintf(f, "upper %d,lower %d,overlap %f\n", r.LowerBound99th.Int64, r.UpperBound99th.Int64, overlapss[i][j])
			for _, t := range r.TestVariants {

				fmt.Fprintf(f, "%d,%d,%d,%f,\"%s\",%s,\"%s\",%f,%f\n", i, r.LowerBound99th.Int64, r.UpperBound99th.Int64, overlapss[i][j], strings.ReplaceAll(t.TestID.String(), "\"", "\"\""), t.VariantHash, strings.ReplaceAll(t.Variant.String(), "\"", "\"\""), t.CurrentVerdictsFailureRate, t.PreviousVerdictsFailureRate)
			}
		}
		//		fmt.Fprint(f, "\n")
	}
	err = f.Close()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("CSV file written successfully")
	type Regression struct {
		TestID                      string
		VariantHash                 string
		Variant                     string
		CurrentVerdictsFailureRate  float64
		PreviousVerdictsFailureRate float64
		StartHour                   time.Time
		LowerBound99th              int64
		UpperBound99th              int64
	}
	// Write JSON file
	data := [][]Regression{}
	for _, g := range groups {
		onegroup := []Regression{}
		for _, r := range g {
			for _, t := range r.TestVariants {
				onegroup = append(onegroup, Regression{
					TestID:                      t.TestID.String(),
					VariantHash:                 t.VariantHash.String(),
					Variant:                     t.Variant.String(),
					CurrentVerdictsFailureRate:  t.CurrentVerdictsFailureRate,
					PreviousVerdictsFailureRate: t.PreviousVerdictsFailureRate,
					StartHour:                   t.StartHour.Timestamp,
					LowerBound99th:              r.LowerBound99th.Int64,
					UpperBound99th:              r.UpperBound99th.Int64,
				})
			}
		}
		data = append(data, onegroup)
	}
	jsonString, _ := json.Marshal(data)
	os.WriteFile(fmt.Sprintf("grouping_flaky_%s.json", time.Now().String()), jsonString, os.ModePerm)
	fmt.Println("JSON file written successfully")
}
