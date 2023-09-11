// Copyright 2023 The LUCI Authors.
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

package ui

import (
	"fmt"
	"slices"
	"strings"

	"go.chromium.org/luci/config"
	"go.chromium.org/luci/gae/service/datastore"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"go.chromium.org/luci/server/router"
	"go.chromium.org/luci/server/templates"

	"go.chromium.org/luci/config_service/internal/acl"
	"go.chromium.org/luci/config_service/internal/model"
)

func configSetPage(c *router.Context) error {
	ctx := c.Request.Context()
	csName := config.Set(strings.Trim(c.Params.ByName("ConfigSet"), "/"))
	if err := csName.Validate(); err != nil {
		return status.Errorf(codes.InvalidArgument, "invalid config set %q: %s", csName, err)
	}

	switch canRead, err := acl.CanReadConfigSet(ctx, csName); {
	case err != nil:
		return status.Errorf(codes.Internal, "failed to check read access: %s", err)
	case !canRead:
		return status.Errorf(codes.NotFound, "no permission to read config set %q or config doesn't exist", csName)
	}
	cs := &model.ConfigSet{ID: csName}
	switch err := datastore.Get(ctx, cs); {
	case err == datastore.ErrNoSuchEntity:
		return status.Errorf(codes.NotFound, "no permission to read config set %q or config doesn't exist", csName)
	case err != nil:
		return status.Errorf(codes.Internal, "failed to load config set: %s", err)
	}

	var attempt *model.ImportAttempt
	var files []*model.File
	eg, ectx := errgroup.WithContext(ctx)

	eg.Go(func() error {
		attempt = &model.ImportAttempt{
			ConfigSet: datastore.KeyForObj(ctx, cs),
		}
		if err := datastore.Get(ectx, attempt); err != nil {
			return fmt.Errorf("failed to load import attempt entity: %w", err)
		}
		return nil
	})
	eg.Go(func() error {
		q := datastore.NewQuery(model.FileKind).Ancestor(datastore.MakeKey(ctx, model.ConfigSetKind, string(csName), model.RevisionKind, cs.LatestRevision.ID))
		if err := datastore.GetAll(ectx, q, &files); err != nil {
			return fmt.Errorf("failed to query all files: %w", err)
		}
		slices.SortFunc[[]*model.File, *model.File](files, func(a, b *model.File) int {
			return strings.Compare(a.Path, b.Path)
		})
		return nil
	})
	if err := eg.Wait(); err != nil {
		return status.Errorf(codes.Internal, "%s", err)
	}

	templates.MustRender(ctx, c.Writer, "pages/config_set.html", map[string]any{
		"ConfigSetName": csName,
		"ConfigSet":     cs,
		"Attempt":       attempt,
		"Files":         files,
	})
	return nil
}
