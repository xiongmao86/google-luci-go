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
	"strings"

	bbpb "go.chromium.org/luci/buildbucket/proto"
)

type CIPDPkgs map[string]map[string]string // dir -> pkg -> ver

// fromBuildbucketAgentInputData converts map[string]*bbpb.InputDataRef to CIPDPkgs.
func fromBuildbucketAgentInputData(data map[string]*bbpb.InputDataRef) CIPDPkgs {
	m := make(CIPDPkgs)
	for dir, pkgs := range data {
		if pkgs.GetCIPD() == nil {
			continue
		}
		m[dir] = map[string]string{}
		for _, spec := range pkgs.GetCipd().GetSpecs() {
			m[dir][spec.Package] = spec.Version
		}
	}
	return m
}

// toBuildbucketAgentInputData converts CIPDPkgs to map[string]*bbpb.InputDataRef
func toBuildbucketAgentInputData(cipdPkgs CIPDPkgs) map[string]*bbpb.InputDataRef {
	data := make(map[string]*bbpb.InputDataRef)
	for dir, pkgs := range cipdPkgs {
		specs := make([]*bbpb.InputDataRef_CIPD_PkgSpec, len(pkgs))
		for pkg, ver := range pkgs {
			specs = append(specs, &bbpb.InputDataRef_CIPD_PkgSpec{
				Package: pkg,
				Version: ver,
			})
		}
		data[dir] = &bbpb.InputDataRef{
			CIPD: &bbpb.InputDataRef_CIPD{
				Specs: specs,
			},
		}
	}
	return data
}

func updateCIPDPkgs(current CIPDPkgs, other map[string]string) CIPDPkgs {
	for dirPkg, ver := range other {
		dir := "."
		pkg := dirPkg
		if toks := strings.SplitN(dirPkg, ":", 2); len(toks) > 1 {
			dir, pkg = toks[0], toks[1]
			if dir == "" {
				dir = "."
			}
		}
		if ver == "" {
			delete(current[dir], pkg)
		} else {
			curPkgs, ok := current[dir]
			if !ok {
				curPkgs = map[string]string{}
				current[dir] = curPkgs
			}
			curPkgs[pkg] = ver
		}
	}
	return current
}
