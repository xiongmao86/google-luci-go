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

package datastore_test

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	projectconfigpb "go.chromium.org/luci/milo/proto/projectconfig"
)

// ConsoleWithLegacyDirectProto is a copy of a datastore record with a legacy proto field as of 2025-03-17.
type ConsoleWithLegacyDirectProto struct {
	_kind          string         `gae:"$kind,Console"`
	Parent         *datastore.Key `gae:"$parent"`
	ID             string         `gae:"$id"`
	Ordinal        int
	ConfigURL      string
	ConfigRevision string `gae:",noindex"`
	Builders       []string
	Def            projectconfigpb.Console `gae:",noindex"`
	Realm          string
	_              datastore.PropertyMap `gae:"-,extra"`
}

// ConsoleWithCompatibleProto is a copy of the datastore record with the old proto replaced with a new proto field.
type ConsoleWithCompatibleProto struct {
	_kind          string         `gae:"$kind,Console"`
	Parent         *datastore.Key `gae:"$parent"`
	ID             string         `gae:"$id"`
	Ordinal        int
	ConfigURL      string
	ConfigRevision string `gae:",noindex"`
	Builders       []string
	Def            *projectconfigpb.Console `gae:"Def,legacy"`
	Realm          string
	// Specifically do not include an extra field. We *want* the read to fail.
}

func TestCanReadObsoleteProto(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	ctx = memory.Use(ctx)
	datastore.GetTestable(ctx).Consistent(true)

	recordWithLegacyProto := ConsoleWithLegacyDirectProto{
		Parent:         nil,
		ID:             "moneycat",
		Ordinal:        7,
		ConfigURL:      "file:///dev/null",
		ConfigRevision: "aeaeae",
		Builders: []string{
			"builder 1",
			"builder 2",
		},
		Def: projectconfigpb.Console{
			Id:      "a",
			Name:    "b",
			RepoUrl: "c",
			Refs: []string{
				"d",
				"e",
				"f",
			},
			ExcludeRef:   "g",
			ManifestName: "h",
			Builders: []*projectconfigpb.Builder{
				&projectconfigpb.Builder{
					Name:      "i",
					ShortName: "j",
				},
			},
		},
	}

	expectedNewRecord := ConsoleWithCompatibleProto{
		Parent:         nil,
		ID:             "moneycat",
		Ordinal:        7,
		ConfigURL:      "file:///dev/null",
		ConfigRevision: "aeaeae",
		Builders: []string{
			"builder 1",
			"builder 2",
		},
		Def: &projectconfigpb.Console{
			Id:      "a",
			Name:    "b",
			RepoUrl: "c",
			Refs: []string{
				"d",
				"e",
				"f",
			},
			ExcludeRef:   "g",
			ManifestName: "h",
			Builders: []*projectconfigpb.Builder{
				&projectconfigpb.Builder{
					Name:      "i",
					ShortName: "j",
				},
			},
		},
	}

	if err := datastore.Put(ctx, &recordWithLegacyProto); err != nil {
		t.Errorf("failed to put: %s", err)
	}

	newRecord := ConsoleWithCompatibleProto{
		ID: "moneycat",
	}

	if err := datastore.Get(ctx, &newRecord); err != nil {
		t.Errorf("failed to read old record: %s", err)
	}

	assert.That(t, newRecord, should.Match(expectedNewRecord, cmp.AllowUnexported(expectedNewRecord)))
}
