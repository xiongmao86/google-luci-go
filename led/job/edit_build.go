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

package job

import (
	"github.com/golang/protobuf/proto"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
)

// BuildEditor represents mutations you can make on a bbpb.Build.
//
// Implements job.HighLevelEditor.
type BuildEditor struct {
	b *bbpb.Build

	err error
}

func NewBuildEditor(b *bbpb.Build) *BuildEditor {
	return &BuildEditor{b: b, err: nil}
}

// HighLevelEdit runs a mutator function on bbpb.Build.
//
// If one of the edit operations has an error, further method calls on the
// BuildEditor are ignored and this returns the error.
func (be *BuildEditor) HighLevelEdit(cb func(m HighLevelEditor)) error {
	cb(be)
	return be.Close()
}

func (be *BuildEditor) Close() error {
	return be.err
}

func (be *BuildEditor) tweak(fn func() error) {
	if be.err == nil {
		be.err = fn()
	}
}

func (be *BuildEditor) ClearCurrentIsolated() {
	be.tweak(func() error {
		inputData := be.b.GetInfra().GetBuildbucket().GetAgent().GetInput().GetData()
		for dir, ref := range inputData {
			casRef := ref.GetCas()
			if casRef == nil {
				continue
			}
			delete(inputData, dir)
		}
		return nil
	})
}

func (be *BuildEditor) ClearDimensions() {
	be.tweak(func() error {
		be.b.Infra.Swarming.TaskDimensions = nil
		return nil
	})
}

func (be *BuildEditor) SetDimensions(dims ExpiringDimensions) {
	be.ClearDimensions()
	dec := DimensionEditCommands{}
	for key, vals := range dims {
		dec[key] = &DimensionEditCommand{SetValues: vals}
	}
	be.EditDimensions(dec)
}

func (be *BuildEditor) EditDimensions(dimEdits DimensionEditCommands) {

}

func (be *BuildEditor) CIPDPkgs(cipdPkgs CIPDPkgs) {

}

func (be *BuildEditor) Env(env map[string]string) {

}

func (be *BuildEditor) PrefixPathEnv(values []string) {
	InputDataRef.OnPath?
}

func (be *BuildEditor) Priority(priority int32) {
	be.tweak(func() error {
		if priority < 0 {
			return errors.Reason("negative Priority argument: %d", priority).Err()
		}

		be.b.Infra.Swarming.Priority = priority
		return nil
	})

}

func (be *BuildEditor) SwarmingHostname(host string) {
	be.tweak(func() (err error) {
		if host == "" {
			return errors.New("empty SwarmingHostname")
		}

		be.b.Infra.Swarming.Hostname = host
		return nil
	})
}

func (be *BuildEditor) Experimental(isExperimental bool) {
	be.b.Input.Experimental = isExperimental
	be.Experiments(map[string]bool{"luci.non_production": isExperimental})
}

func (be *BuildEditor) Experiments(exps map[string]bool) {
	be.tweak(func() error {
		enabled := stringset.NewFromSlice(be.b.Input.Experiments...)
		reasons := be.b.Infra.GetBuildbucket().GetExperimentReasons()
		if reasons == nil {
			reasons = make(map[string]bbpb.BuildInfra_Buildbucket_ExperimentReason)
		}
		for k, v := range exps {
			if v {
				enabled.Add(k)
			} else {
				enabled.Del(k)
			}
			reasons[k] = bbpb.BuildInfra_Buildbucket_EXPERIMENT_REASON_REQUESTED
		}
		be.b.Input.Experiments = enabled.ToSortedSlice()
		switch {
		case be.b.Infra.GetBuildbucket() == nil:
			be.b.Infra.Buildbucket = &bbpb.BuildInfra_Buildbucket{
				ExperimentReasons: reasons,
			}
		default:
			be.b.Infra.Buildbucket.ExperimentReasons = reasons
		}
		return nil
	})
}

func (be *BuildEditor) Properties(props map[string]string, auto bool) {

}

func (be *BuildEditor) TaskPayloadSource(cipdPkg, cipdVers string) {
	be.tweak(func() error {
		if cipdPkg != "" {
			be.b.Exe.CipdPackage = cipdPkg
			if cipdVers == "" {
				be.b.Exe.CipdVersion = "latest"
			} else {
				be.b.Exe.CipdVersion = cipdVers
			}
		} else if cipdPkg == "" && cipdVers == "" {
			be.b.Exe.CipdPackage = ""
			be.b.Exe.CipdVersion = ""
		} else {
			return errors.Reason(
				"cipdPkg and cipdVers must both be set or both be empty: cipdPkg=%q cipdVers=%q",
				cipdPkg, cipdVers).Err()
		}
		return nil
	})
}

func (be *BuildEditor) TaskPayloadPath(path string) {
	be.tweak(func() error {
		if be.b.GetInfra().GetBbagent() != nil {
			be.b.Infra.Bbagent.PayloadPath = path
		}
		if be.b.GetInfra().GetBuildbucket().GetAgent() != nil {
			purposes := be.b.Infra.Buildbucket.Agent.Purposes
			for dir, p := range purposes {
				if p == bbpb.BuildInfra_Buildbucket_Agent_PURPOSE_EXE_PAYLOAD {
					delete(purposes, dir)
				}
			}
			purposes[path] = bbpb.BuildInfra_Buildbucket_Agent_PURPOSE_EXE_PAYLOAD
		}
		return nil
	})
}

func (be *BuildEditor) TaskPayloadCmd(args []string) {
	be.tweak(func() error {
		if len(args) == 0 {
			args = []string{"luciexe"}
		}
		be.b.Exe.Cmd = args
		return nil
	})
}

func (be *BuildEditor) ClearGerritChanges() {
	be.tweak(func() error {
		be.b.Input.GerritChanges = nil
		return nil
	})
}

func (be *BuildEditor) AddGerritChange(cl *bbpb.GerritChange) {
	if cl == nil {
		return
	}

	be.tweak(func() error {
		gc := &be.b.Input.GerritChanges
		for _, change := range *gc {
			if proto.Equal(change, cl) {
				return nil
			}
		}
		*gc = append(*gc, cl)
		return nil
	})
}

func (be *BuildEditor) RemoveGerritChange(cl *bbpb.GerritChange) {
	if cl == nil {
		return
	}

	be.tweak(func() error {
		gc := &be.b.Input.GerritChanges
		for idx, change := range *gc {
			if proto.Equal(change, cl) {
				*gc = append((*gc)[:idx], (*gc)[idx+1:]...)
				return nil
			}
		}
		return nil
	})
}

func (be *BuildEditor) GitilesCommit(commit *bbpb.GitilesCommit) {
	be.tweak(func() error {
		be.b.Input.GitilesCommit = commit
		return nil
	})
}
