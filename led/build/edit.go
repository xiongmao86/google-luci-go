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

package build

import (
	"encoding/json"
	"strings"

	"github.com/golang/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/luciexe/exe"
)

// EnsureBasics ensures that the following fields are non-nil:
//
//	  b.Exe
//	  b.Infra
//		b.Infra.Buildbucket
//	  b.Infra.Logdog
//	  b.Infra.Swarming
//	  b.Input
//	  b.Input.Properties
func ensureBuildBasic(b *bbpb.Build) {
	proto.Merge(b, &bbpb.Build{
		Exe: &bbpb.Executable{},
		Input: &bbpb.Build_Input{
			Properties: &structpb.Struct{},
		},
		Infra: &bbpb.BuildInfra{
			Buildbucket: &bbpb.BuildInfra_Buildbucket{
				Agent: &
			},
			Swarming:    &bbpb.BuildInfra_Swarming{},
			Logdog:      &bbpb.BuildInfra_LogDog{},
		},
	})
}

type Editor struct {
	b *bbpb.Build

	err error
}

// NewEditor returns an Editor for bbpb.Build.
func NewEditor(b *bbpb.Build) *Editor {
	if b == nil {
		panic(errors.New("impossible: only supported for Buildbucket builds"))
	}
	ensureBuildBasic(b)
	return &Editor{b, nil}
}

func (e *Editor) tweak(fn func() error) {
	if e.err == nil {
		e.err = fn()
	}
}

func (e *Editor) Err() error {
	return e.err
}

func (e *Editor) ClearGerritChanges() {
	e.tweak(func() error {
		e.b.Input.GerritChanges = nil
		return nil
	})
}

func (e *Editor) AddGerritChange(cl *bbpb.GerritChange) {
	if cl == nil {
		return
	}

	e.tweak(func() error {
		gc := &e.b.Input.GerritChanges
		for _, change := range *gc {
			if proto.Equal(change, cl) {
				return nil
			}
		}
		*gc = append(*gc, cl)
		return nil
	})
}

func (e *Editor) RemoveGerritChange(cl *bbpb.GerritChange) {
	if cl == nil {
		return
	}

	e.tweak(func() error {
		gc := &e.b.Input.GerritChanges
		for idx, change := range *gc {
			if proto.Equal(change, cl) {
				*gc = append((*gc)[:idx], (*gc)[idx+1:]...)
				return nil
			}
		}
		return nil
	})
}

func (e *Editor) Properties(props map[string]string, auto bool) {
	if len(props) == 0 {
		return
	}
	e.tweak(func() error {
		toWrite := map[string]interface{}{}

		for k, v := range props {
			if v == "" {
				toWrite[k] = nil
			} else {
				var obj interface{}
				if err := json.Unmarshal([]byte(v), &obj); err != nil {
					if !auto {
						return err
					}
					obj = v
				}
				toWrite[k] = obj
			}
		}

		if err := exe.WriteProperties(e.b.Input.Properties, toWrite); err != nil {
			panic(errors.Annotate(err, "impossible").Err())
		}

		return nil
	})
}

func (e *Editor) CIPDPkgs(cipdPkgs map[string]string) {
	if len(cipdPkgs) == 0 {
		return
	}
	e.tweak(func() error {

		currentPkgs := fromBuildbucketAgentInputData(e.b.Infra.Buildbucket.Agent.Input.Data)
		updatedPkgs := updateCIPDPkgs(currentPkgs, cipdPkgs)
		e.b.Infra.Buildbucket.Agent.Input.Data = toBuildbucketAgentInputData(updatedPkgs)
		return nil
	})
}
