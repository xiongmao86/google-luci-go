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

package bbfacade

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"google.golang.org/protobuf/proto"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	bbutil "go.chromium.org/luci/buildbucket/protoutil"
	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"

	"go.chromium.org/luci/cv/internal/buildbucket"
	"go.chromium.org/luci/cv/internal/run"
	"go.chromium.org/luci/cv/internal/tryjob"
)

// AcceptedAdditionalPropKeys are additional properties keys that if present
// in the build, LUCI CV should still consider the build as reusable.
var AcceptedAdditionalPropKeys = stringset.NewFromSlice(
	"$recipe_engine/cq",
	"$recipe_engine/cv", // future proof
	"requester",
)

var searchBuildsMask *bbpb.BuildMask

func init() {
	searchBuildsMask = proto.Clone(TryjobBuildMask).(*bbpb.BuildMask)
	if err := searchBuildsMask.Fields.Append((*bbpb.Build)(nil),
		"builder",
		"input.gerrit_changes",
		"infra.buildbucket.requested_properties",
	); err != nil {
		panic(err)
	}
}

// SearchResult is a single unit of search result.
//
// Contains either matching Tryjob or error. The Tryjob only populates following
// fields:
//   * ExternalID
//   * Definition
//   * Status
//   * Result
type SearchResult struct {
	Tryjob *tryjob.Tryjob
	Err    error
}

// Search searches Buildbucket for builds that matches all provided CLs and
// any of the provided definition.
//
// Also filters out builds that specify extra properties (excluding the one in
// `AcceptedPropertyKeys`) in ScheduleBuild.
//
// Uses the provided `luciProject` for authentication. If any of the given
// definitions defines builder from other LUCI Project, this other LUCI Project
// should grant bucket READ permission to the provided `luciProject`.
// Otherwise, the builds won't show up in the search result.
//
// Returns a channel of SearchResult. The caller should keep reading from the
// channel until it is drained even if it gets error from the result to avoid
// leaking goroutine.
func (f *Facade) Search(ctx context.Context, cls []*run.RunCL, definitions []*tryjob.Definition, luciProject string) (<-chan SearchResult, error) {
	workers, err := f.makeSearchWorkers(ctx, cls, definitions, luciProject)
	if err != nil {
		return nil, err
	}
	mergedResult := make(chan SearchResult)
	var stopIndicator int32
	shouldStopFn := func() bool {
		return atomic.LoadInt32(&stopIndicator) > 0
	}
	var wg sync.WaitGroup
	wg.Add(len(workers))
	for _, worker := range workers {
		worker.shouldStop = shouldStopFn
		go func(ctx context.Context, worker searchWorker) {
			defer wg.Done()
			go worker.search(ctx)
			for res := range worker.resultCh {
				if res.Err != nil {
					atomic.AddInt32(&stopIndicator, 1)
				}
				mergedResult <- res
			}
		}(ctx, worker)
	}
	go func() {
		wg.Wait()
		close(mergedResult)
	}()
	return mergedResult, nil
}

// searchWorker is a worker search builds against a single Buildbucket host.
//
// The matching build will be pushed to `resultCh` one by one including any
// error occurred during the search. `resultCh` is closed when either a error
// is returned or all matching builds have been exhausted.
//
// Algorithm for searching:
//  * Pick the CL with smallest (patchset - min_equivalent_patchset) as the
//    search predicate
//  * Page the search response and accept a build if
//    * The Gerrit changes of the build matches the input CLs. Match means
//      host and change number are the same and the patchset is in between
//      cl.min_equivalent_patchset and cl.patchset
//    * The builder of the build should be either the main builder or the
//      equivalent builder of any of the input definitions
//    * The requested properties only have keys specified in
//      `AcceptedPropertyKeys`
type searchWorker struct {
	bbHost           string
	luciProject      string
	bbClient         buildbucket.Client
	clSearchTarget   *run.RunCL
	acceptedCLRanges map[string]struct {
		minIncl, maxIncl int64
	}
	builderToDefinition map[string]*tryjob.Definition
	shouldStop          func() bool
	resultCh            chan SearchResult
}

func (f *Facade) makeSearchWorkers(ctx context.Context, cls []*run.RunCL, definitions []*tryjob.Definition, luciProject string) ([]searchWorker, error) {
	acceptedCLRanges := make(map[string]struct {
		minIncl, maxIncl int64
	}, len(cls))
	var clWithSmallestPatchsetRange *run.RunCL
	var smallestRange int64
	for _, cl := range cls {
		psRange := struct {
			minIncl int64
			maxIncl int64
		}{int64(cl.Detail.GetMinEquivalentPatchset()), int64(cl.Detail.GetPatchset())}
		acceptedCLRanges[formatChangeID(cl.Detail.GetGerrit().GetHost(), cl.Detail.GetGerrit().GetInfo().GetNumber())] = psRange
		if r := psRange.maxIncl - psRange.minIncl + 1; smallestRange == 0 || r < smallestRange {
			clWithSmallestPatchsetRange = cl
			smallestRange = r
		}
	}

	var hostToWorker = make(map[string]searchWorker)
	for _, def := range definitions {
		if def.GetBuildbucket() == nil {
			panic(fmt.Errorf("call buildbucket backend for non-buildbucket definition: %s", def))
		}
		bbHost := def.GetBuildbucket().GetHost()
		bbClient, err := f.ClientFactory.MakeClient(ctx, bbHost, luciProject)
		if err != nil {
			return nil, err
		}
		if _, ok := hostToWorker[bbHost]; !ok {
			hostToWorker[bbHost] = searchWorker{
				bbHost:              bbHost,
				luciProject:         luciProject,
				bbClient:            bbClient,
				acceptedCLRanges:    acceptedCLRanges,
				clSearchTarget:      clWithSmallestPatchsetRange,
				builderToDefinition: make(map[string]*tryjob.Definition),
				resultCh:            make(chan SearchResult),
			}
		}
		worker := hostToWorker[bbHost]
		worker.builderToDefinition[bbutil.FormatBuilderID(def.GetBuildbucket().GetBuilder())] = def
		if def.GetEquivalentTo() != nil {
			worker.builderToDefinition[bbutil.FormatBuilderID(def.GetEquivalentTo().GetBuildbucket().GetBuilder())] = def
		}
	}
	ret := make([]searchWorker, 0, len(hostToWorker))
	for _, worker := range hostToWorker {
		ret = append(ret, worker)
	}
	return ret, nil
}

func (sw *searchWorker) search(ctx context.Context) {
	defer close(sw.resultCh)
	changeDetail := sw.clSearchTarget.Detail
	gc := &bbpb.GerritChange{
		Host:    changeDetail.GetGerrit().GetHost(),
		Project: changeDetail.GetGerrit().GetInfo().GetProject(),
		Change:  changeDetail.GetGerrit().GetInfo().GetNumber(),
	}
	req := &bbpb.SearchBuildsRequest{
		Predicate: &bbpb.BuildPredicate{
			GerritChanges:       []*bbpb.GerritChange{gc},
			IncludeExperimental: true,
		},
		Mask: searchBuildsMask,
	}
	for ps := changeDetail.GetPatchset(); ps >= changeDetail.GetMinEquivalentPatchset(); ps-- {
		gc.Patchset = int64(ps)
		req.PageToken = ""
		for {
			if sw.shouldStop() {
				return
			}
			res, err := sw.bbClient.SearchBuilds(ctx, req)
			if err != nil {
				sw.resultCh <- SearchResult{Err: errors.Annotate(err, "failed to call buildbucket.SearchBuilds").Tag(transient.Tag).Err()}
				return
			}
			for _, build := range res.GetBuilds() {
				if def, ok := sw.canUseBuild(build); ok {
					tj, err := sw.toTryjob(ctx, build, def)
					if err != nil {
						sw.resultCh <- SearchResult{Err: err}
						return
					}
					sw.resultCh <- SearchResult{Tryjob: tj}
				}
			}
			if res.NextPageToken == "" {
				break
			}
			req.PageToken = res.NextPageToken
		}
	}
}

func (sw searchWorker) canUseBuild(build *bbpb.Build) (*tryjob.Definition, bool) {
	switch def, matchBuilder := sw.builderToDefinition[bbutil.FormatBuilderID(build.GetBuilder())]; {
	case !matchBuilder:
	case !sw.matchCLs(build):
	case hasAdditionalProperties(build):
	default:
		return def, true
	}
	return nil, false
}

func (sw searchWorker) matchCLs(build *bbpb.Build) bool {
	gcs := build.GetInput().GetGerritChanges()
	changeToPatchset := make(map[string]int64, len(gcs))
	for _, gc := range gcs {
		changeToPatchset[formatChangeID(gc.GetHost(), gc.GetChange())] = gc.GetPatchset()
	}
	if len(changeToPatchset) != len(sw.acceptedCLRanges) {
		return false
	}
	for changeID, ps := range changeToPatchset {
		switch psRange, ok := sw.acceptedCLRanges[changeID]; {
		case !ok:
			return false
		case ps < psRange.minIncl:
			return false
		case ps > psRange.maxIncl:
			return false
		}
	}
	return true
}

func hasAdditionalProperties(build *bbpb.Build) bool {
	props := build.GetInfra().GetBuildbucket().GetRequestedProperties().GetFields()
	for key := range props {
		if !AcceptedAdditionalPropKeys.Has(key) {
			return true
		}
	}
	return false
}

func formatChangeID(host string, changeNum int64) string {
	return fmt.Sprintf("%s/%d", host, changeNum)
}

func (sw *searchWorker) toTryjob(ctx context.Context, build *bbpb.Build, def *tryjob.Definition) (*tryjob.Tryjob, error) {
	status, result, err := toTryjobStatusAndResult(ctx, build)
	if err != nil {
		return nil, err
	}
	return &tryjob.Tryjob{
		ExternalID: tryjob.MustBuildbucketID(sw.bbHost, build.Id),
		Definition: def,
		Status:     status,
		Result:     result,
	}, nil
}
