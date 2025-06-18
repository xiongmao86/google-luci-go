// Copyright 2025 The LUCI Authors.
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

package notify

import (
	"context"
	"time"
	"fmt"
	"net/http"
	"github.com/golang/protobuf/proto"
	"strings"


	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/gae/service/datastore"
	config "go.chromium.org/luci/luci_notify/config"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/config/validation"
	notifypb "go.chromium.org/luci/luci_notify/api/config"
	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/grpc/prpc"
	"go.chromium.org/luci/server/mailer"
	"go.chromium.org/luci/server/auth"

	"go.chromium.org/luci/luci_notify/common"
)
func GetTwoMockBuilderHealthNotifiers() []*notifypb.BuilderHealthNotifier {
	// First BuilderHealthNotifier object
	bhn1 := &notifypb.BuilderHealthNotifier{
		OwnerEmail:       "rgw@google.com",
		Disable:          false,
		NotifyAllHealthy: true,
		Builders: []*notifypb.Builder{ // Use the nested Builder type
			{
				Bucket: "ci",
				Name:   "3pp-windows-amd64-packager",
			},
			{
				Bucket: "ci",
				Name:   "linux-archive-rel",
			},
		},
	}

	// Second BuilderHealthNotifier object
	bhn2 := &notifypb.BuilderHealthNotifier{
		OwnerEmail:       "rgw@google.com",
		Disable:          false,
		NotifyAllHealthy: false, // Bob only wants notifications when unhealthy
		Builders: []*notifypb.Builder{
			{
				Bucket: "ci",
				Name:   "linux-presubmit",
			},
			{
				Bucket: "ci",
				Name:   "linux-code-coverage",
			},
		},
	}

	// Return a slice containing both objects
	return []*notifypb.BuilderHealthNotifier{bhn1, bhn2}
}

func NotifyOwners(c context.Context) error {
	t, err := auth.GetRPCTransport(c, auth.AsSelf)
			if err != nil {
				return err
			}
	bbclient := buildbucketpb.NewBuildersClient(&prpc.Client{
				C:       &http.Client{Transport: t},
				Host:    "cr-buildbucket.appspot.com",
				Options: prpc.DefaultOptions(),
			})

	fmt.Println("notifiying owners")
	c, cancel := context.WithTimeout(c, time.Minute)
	defer cancel()

	appID, err := common.GetAppID(c)
	if err != nil {
		return errors.Annotate(err, "failed to get app ID").Err()
	}
	cfgName := appID + ".cfg"
	logging.Debugf(c, "fetching configs for %s", cfgName)
	lucicfg := cfgclient.Client(c)
	configs, err := lucicfg.GetProjectConfigs(c, cfgName, false)
	// if err != nil {
	// 	return errors.Annotate(err, "while fetching project configs").Err()
	// }
	logging.Infof(c, "got %d project configs", len(configs))
	// Test code here
	notifyOwnersHelper(c,GetTwoMockBuilderHealthNotifiers(), bbclient, "chromium")
	// End test code here

	// Load revisions of the existing projects from Datastore.
	projectRevisions := map[string]string{} // project id -> revision
	err = datastore.Run(c, datastore.NewQuery("Project"), func(p *config.Project) error {
		projectRevisions[p.Name] = p.Revision
		return nil
	})
	if err != nil {
		return err
	}

	// Update each project concurrently.
	err = parallel.WorkPool(10, func(work chan<- func() error) {
		for _, cfg := range configs {
			work <- func() error {
				projectID := cfg.ConfigSet.Project()
				project := &notifypb.ProjectConfig{}
				if err := proto.UnmarshalText(cfg.Content, project); err != nil {
					return errors.Fmt("unmarshalling project config: %w", err)
				}

				ctx := &validation.Context{Context: c}
				ctx.SetFile(cfgName)
				if err := notifyOwnersHelper(c, project.BuilderHealthNotifier, bbclient, projectID); err != nil {
					return errors.Fmt("importing project %q: %w", projectID, err)
				}
				return nil
			}
		}
	})
	if err != nil {
		return err
	}
	return nil
}

func generateEmail(
	ownerEmail string,
	unhealthyCount int,
	totalBuilders int,
	unhealthyBuildersHTML string, // HTML string for unhealthy builder list (e.g., <ul><li>...</li></ul>)
	healthyBuildersHTML string,   // HTML string for healthy builder list (e.g., <ul><li>...</li></ul>)
	healthDocLink string,
	preferencesDocLink string,
) string {
	htmlBody := fmt.Sprintf(`
	<html>
	<head>
		<meta charset="utf-8">
	</head>
	<body>
		<p>Hello,</p>
		<p>You are receiving this because builders owned by <strong>%[1]s</strong> contain an unhealthy builder score. <strong>%[2]d</strong> of your <strong>%[3]d</strong> builders are in bad health.</p>

		<p><strong>Unhealthy Builders:</strong></p>
		%[4]s

		<p><strong>Healthy Builders:</strong></p>
		%[5]s

		<p>For more information on builder health, please see the <a href="%[6]s">Builder Health Documentation</a>.</p>
		<p>To change your email preferences, please update <a href="%[7]s">builder-owners.star</a>.</p>
	</body>
	</html>
	`,
		ownerEmail,
		unhealthyCount,
		totalBuilders,
		unhealthyBuildersHTML,
		healthyBuildersHTML,
		healthDocLink,
		preferencesDocLink,
	)
	return htmlBody
}

// BuilderInfo represents a single builder in the health report.
type BuilderInfo struct {
	Name    string
	Link    string
	Description string
}

func formatBuildersToHTML(builders []BuilderInfo) string {
    if len(builders) == 0 {
		return ""
    }
	htmlOutput := "<ul>" // Start the unordered list
	for _, builder := range builders {
		htmlOutput += "<li>" // Start list item

		// Add builder name and link
		htmlOutput += fmt.Sprintf(`<strong><a href="%s">%s</a>:</strong>`, builder.Link, builder.Name)

		for _, description := range strings.Split(builder.Description,";") {
			htmlOutput += fmt.Sprintf(`<li>%s</li>`, description)
		}
		htmlOutput += "</li>" // End list item
	}
	htmlOutput += "</ul>" // End the unordered list

	return htmlOutput
}

func notifyOwnersHelper(c context.Context, bhn []*notifypb.BuilderHealthNotifier, bbclient buildbucketpb.BuildersClient, project string) error {
	for _, builderHealthNotifier := range bhn {
		email := builderHealthNotifier.OwnerEmail
		healthyBuilders := []BuilderInfo{}
		unhealthyBuilders := []BuilderInfo{}
		for _, builder := range builderHealthNotifier.Builders {
			fmt.Println(builder)
			req := &buildbucketpb.GetBuilderRequest{
				Id: &buildbucketpb.BuilderID{
					Project: "chromium",
					Bucket: builder.Bucket,
					Builder: builder.Name,
				},
				Mask: &buildbucketpb.BuilderMask{
					Type: 2,
				},
			}
			builderItem, err := bbclient.GetBuilder(c, req)
			if err != nil {
				return err
			}
			healthStatus := builderItem.Metadata.Health
			if healthStatus.HealthScore == 10 {
				healthyBuilders = append(healthyBuilders,
				BuilderInfo{
						Name: fmt.Sprintf("%s.%s:%s", project, builder.Bucket, builder.Name),
						Link: "link",
						Description: healthStatus.Description,
					})
			} else {
				unhealthyBuilders = append(unhealthyBuilders,
				BuilderInfo{
						Name: fmt.Sprintf("%s.%s:%s", project, builder.Bucket, builder.Name),
						Link: "link",
						Description: healthStatus.Description,
					})
			}
		}
		mailer.Send(c, &mailer.Mail{
			To:       []string{"rgw@google.com"},
			Subject:  fmt.Sprintf("Builder Health For %s - %s of %s Are in Bad Health", email, len(unhealthyBuilders), len(builderHealthNotifier.Builders)),
			HTMLBody: generateEmail(email, len(unhealthyBuilders), len(builderHealthNotifier.Builders), formatBuildersToHTML(unhealthyBuilders), formatBuildersToHTML(unhealthyBuilders), "healthDocLink", "preferencesDocLink"),
		})
		fmt.Println(generateEmail(email, len(unhealthyBuilders), len(builderHealthNotifier.Builders), formatBuildersToHTML(unhealthyBuilders), formatBuildersToHTML(healthyBuilders), "healthDocLink", "preferencesDocLink"))
	}
	return nil
}