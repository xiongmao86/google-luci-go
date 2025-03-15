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
	"go.chromium.org/luci/common/testing/typed"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/gae/service/datastore/internal/testprotos"
	durationpb "google.golang.org/protobuf/types/known/durationpb"
)

// RecordWithLegacyProtoField contains a testproto.Msg instead of a *testprotos.Msg.
//
// This is wrong, but unfotunately it is used in a few places and isn't compatible with
// *testprotos.Msg.
//
// This is the very last thing we should remove when fixing up copylocks violations.
type RecordWithLegacyProtoField struct {
	_kind     string         `gae:"$kind,AwesomeKind"`
	ID        string         `gae:"$id"`
	TestProto testprotos.Msg `gae:"test_proto"`
}

// RecordWithProtoField uses a TestProtoAdapter to absorb the fields that were the responsibility
// of the direct proto message before.
type RecordWithProtoField struct {
	_kind string `gae:"$kind,AwesomeKind"`
	ID    string `gae:"$id"`
	TestProtoAdapter
	// New writes go here, to testproto2.
	TestProto2 *testprotos.Msg `gae:"test_proto2"`

	// An extra field is available as an absolute last resort, but I like the plan
	// better *without* the extra field.
	// This lets old data continue to be readable without being overly permissive.
	//
	// Extra datastore.PropertyMap `gae:",extra"`
}

// TestProtoAdapter contains the fields in the proto.
type TestProtoAdapter struct {
	Str string               `gae:"test_proto.Str"`
	Dur *durationpb.Duration `gae:"test_proto.Dur"`
}

func TestReadLegacyProto(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ctx = memory.Use(ctx)
	datastore.GetTestable(ctx).Consistent(true)

	old := &RecordWithLegacyProtoField{
		ID: "a",
		TestProto: testprotos.Msg{
			Str: "e",
			Dur: &durationpb.Duration{
				Seconds: 4,
				Nanos:   8,
			},
		},
	}

	if err := datastore.Put(ctx, old); err != nil {
		t.Error(err)
	}

	newHandle := &RecordWithProtoField{
		ID: "a",
	}

	if err := datastore.Get(ctx, newHandle); err != nil {
		t.Error(err)
	}

	expected := &RecordWithProtoField{
		ID: "a",
		TestProtoAdapter: TestProtoAdapter{
			Str: "e",
			Dur: &durationpb.Duration{
				Seconds: 4,
				Nanos:   8,
			},
		},
	}

	if diff := typed.Got(newHandle).Want(expected).Options(cmp.AllowUnexported(*expected)).Diff(); diff != "" {
		t.Errorf("unexpected diff (-want +got): %s", diff)
	}
}
