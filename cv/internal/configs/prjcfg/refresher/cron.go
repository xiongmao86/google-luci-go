// Copyright 2020 The LUCI Authors.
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

package refresher

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/common/sync/parallel"
	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/server/tq"

	cfgpb "go.chromium.org/luci/cv/api/config/v2"
	"go.chromium.org/luci/cv/internal/common"
	"go.chromium.org/luci/cv/internal/configs/prjcfg"
	"go.chromium.org/luci/cv/internal/configs/validation"
)

// configFileName is the config filename of project CV configs.
const configFileName = "commit-queue.cfg"
const ConfigFileName = "commit-queue.cfg"

// PM encapsulates Project Manager notified by the ConfigRefresher.
//
// In production, this will be prjmanager.Notifier.
type PM interface {
	Poke(ctx context.Context, luciProject string) error
	UpdateConfig(ctx context.Context, luciProject string) error
}

// Refresher handles RefreshProjectConfigTask.
type Refresher struct {
	pm  PM
	tqd *tq.Dispatcher
	env *common.Env
}

// NewRefresher creates a new project config Refresher and registers its TQ tasks.
func NewRefresher(tqd *tq.Dispatcher, pm PM, env *common.Env) *Refresher {
	pcr := &Refresher{pm, tqd, env}
	pcr.tqd.RegisterTaskClass(tq.TaskClass{
		ID:           "refresh-project-config",
		Prototype:    &RefreshProjectConfigTask{},
		Queue:        "refresh-project-config",
		Kind:         tq.NonTransactional,
		Quiet:        true,
		QuietOnError: true,
		Handler: func(ctx context.Context, payload proto.Message) error {
			task := payload.(*RefreshProjectConfigTask)
			if err := pcr.refreshProject(ctx, task.GetProject(), task.GetDisable()); err != nil {
				// Never retry tasks because the refresh task is submitted every minute
				// by the AppEngine Cron.
				return common.TQIfy{NeverRetry: true}.Error(ctx, err)
			}
			return nil
		},
	})
	return pcr
}

// SubmitRefreshTasks submits tasks that update config for LUCI projects
// or disable projects that do not have CV config in LUCI Config.
//
// It's expected to be called by a cron.
func (r *Refresher) SubmitRefreshTasks(ctx context.Context) error {
	projects, err := ProjectsWithConfig(ctx)
	if err != nil {
		return err
	}

	// Consider only some projects, regardless of which projects are registered.
	// TODO(crbug/1158505): switch to -dev configs.
	if r.env.IsGAEDev {
		projects = []string{"cq-test"}
	} else {
		for i, p := range projects {
			if p == "cq-test" {
				projects = append(projects[:i], projects[i+1:]...)
				break
			}
		}
	}

	tasks := make([]*tq.Task, len(projects))
	for i, p := range projects {
		tasks[i] = &tq.Task{
			Title: "update/" + p,
			Payload: &RefreshProjectConfigTask{
				Project: p,
			},
		}
	}

	curEnabledProjects, err := prjcfg.GetAllProjectIDs(ctx, true)
	if err != nil {
		return err
	}
	projectsInLUCIConfig := stringset.NewFromSlice(projects...)
	for _, p := range curEnabledProjects {
		if !projectsInLUCIConfig.Has(p) {
			tasks = append(tasks, &tq.Task{
				Title: "disable/" + p,
				Payload: &RefreshProjectConfigTask{
					Project: p,
					Disable: true,
				},
			})
		}
	}

	err = parallel.WorkPool(32, func(workCh chan<- func() error) {
		for _, task := range tasks {
			task := task
			workCh <- func() (err error) {
				if err = r.tqd.AddTask(ctx, task); err != nil {
					logging.Errorf(ctx, "Failed to submit task for %q: %s", task.Title, err)
				}
				return
			}
		}
	})

	if err != nil {
		return err.(errors.MultiError).First()
	}
	return nil
}

func (r *Refresher) refreshProject(ctx context.Context, project string, disable bool) error {
	cb := func(ctx context.Context) error {
		return r.pm.UpdateConfig(ctx, project)
	}
	var err error
	switch disable {
	case true:
		err = errors.Annotate(prjcfg.DisableProject(ctx, project, cb),
			"DisableProject(%q)", project).Err()
	default:
		err = errors.Annotate(updateConfig(ctx, project, cb),
			"UpdateProject(%q)", project).Err()
	}
	if err != nil {
		return err
	}

	if !disable {
		return r.maybePokePM(ctx, project)
	}
	return nil
}

const pokePMInterval = 10 * time.Minute

func (r *Refresher) maybePokePM(ctx context.Context, project string) error {
	now := clock.Now(ctx).UTC()
	offset := common.DistributeOffset(pokePMInterval, "cron-poke", project)
	nextPokeETA := now.Truncate(pokePMInterval).Add(offset)
	if nextPokeETA.Before(now) {
		nextPokeETA = nextPokeETA.Add(pokePMInterval)
	}

	// Cron runs every minute on average and triggers RefreshProjectConfigTask,
	// which may be delayed, so send iff it's less than 1.5 minutes before next
	// poke. This will sometimes result in 2 pokes sent instead of 1, but pokes
	// are less likely to not be sent at all.
	if nextPokeETA.Sub(now) < 90*time.Second {
		return r.pm.Poke(ctx, project)
	}
	return nil
}

// fetchCfg a project config contents from luci-config.
func fetchCfg(ctx context.Context, project string) (*cfgpb.Config, *config.Meta, error) {
	meta := &config.Meta{}
	ret := &cfgpb.Config{}
	err := cfgclient.Get(
		ctx,
		config.ProjectSet(project),
		configFileName,
		cfgclient.ProtoText(ret),
		meta,
	)
	if err != nil {
		return nil, nil, errors.Annotate(err, "failed to get the project config").Err()
	}
	// TODO(yiwzhang): validate the config here again to prevent ingesting a
	// bad version of config that accidentally slips into LUCI Config.
	// See: go.chromium.org/luci/cq/appengine/config
	return ret, meta, nil
}

func updateConfig(ctx context.Context, project string, cb prjcfg.NotifyCallback) error {
	// Check the update with the meta first, before fetching the whole config
	// content.
	meta := &config.Meta{}
	if err := cfgclient.Get(ctx, config.ProjectSet(project), configFileName, nil, meta); err != nil {
		return errors.Annotate(err, "cfgclient.Get").Err()
	}
	switch yes, _, err := prjcfg.ShouldUpdateProject(ctx, meta); {
	case err != nil:
		return err
	case !yes:
		return nil
	}

	// Now, fetch the full content and Update the project config with it.
	cfg, meta, err := fetchCfg(ctx, project)
	if err != nil {
		return err
	}
	if err := validation.ValidateProject(cfg); err != nil {
		// TODO(tandrii): hard fail.
		// return errors.Annotate(err, "new project config is not valid").Err()
		logging.Errorf(ctx, "UpdateProject %q on invalid config: %s", project, err)
	}
	return prjcfg.UpdateProject(ctx, cfg, meta, cb)
}

// ProjectsWithConfig returns all LUCI projects which have CV config.
func ProjectsWithConfig(ctx context.Context) ([]string, error) {
	projects, err := cfgclient.ProjectsWithConfig(ctx, configFileName)
	if err != nil {
		return nil, errors.Annotate(err, "failed to get projects with %q from LUCI Config",
			configFileName).Tag(transient.Tag).Err()
	}
	return projects, nil
}
