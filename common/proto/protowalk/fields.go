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

package protowalk

import (
	"sort"

	"go.chromium.org/luci/common/proto/protowalk/reflectutil"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type planItem struct {
	processorIdx int
	ProcessAttr
	recurseAttr
}

type plan struct {
	desc       protoreflect.MessageDescriptor
	fieldOrder []protoreflect.FieldNumber
	items      map[protoreflect.FieldNumber][]planItem
}

func (p plan) each(cb func(protoreflect.FieldDescriptor, []planItem)) {
	fields := p.desc.Fields()
	for _, fieldNum := range p.fieldOrder {
		cb(fields.ByNumber(fieldNum), p.items[fieldNum])
	}
}

// makePlan generates a plan from msg+processors.
//
// The returned plan is traversable in a deterministic order (using the sorted
// order of the affected Fields' tag numbers in the message).
//
// For each affected field, one or more processors will either need to directly
// process the field, or will need to recurse deeper.
func makePlan(desc protoreflect.MessageDescriptor, processors []FieldProcessor) (ret plan) {
	size := desc.Fields().Len()
	ret.fieldOrder = make([]protoreflect.FieldNumber, 0, size)
	ret.desc = desc
	ret.items = make(map[protoreflect.FieldNumber][]planItem, size)

	// Now for each processor, go over its cached (msg+processor) data, and merge
	// it into the overall plan.
	for procIdx, proc := range processors {
		for _, entry := range setCacheEntry(desc, proc) {
			curPlan, ok := ret.items[entry.field]
			if !ok { // need to add entry.field to ret.fieldOrder
				foIdx := sort.Search(
					len(ret.fieldOrder),
					func(i int) bool {
						return ret.fieldOrder[i] >= entry.field
					})
				// -1 is invalid, but gets overwritten; if we have a bug, -1 will cause an
				// explosion later.
				ret.fieldOrder = append(ret.fieldOrder, -1)
				copy(ret.fieldOrder[foIdx+1:], ret.fieldOrder[foIdx:])
				ret.fieldOrder[foIdx] = entry.field
			}

			// and fold the entry into the overall plan.
			ret.items[entry.field] = append(curPlan, planItem{
				processorIdx: procIdx,
				ProcessAttr:  entry.ProcessAttr,
				recurseAttr:  entry.recurseAttr,
			})
		}
	}

	return
}

// fieldsImpl actually implements the Fields function, using `path` as context
// for the overall path through the proto message.
func fieldsImpl(path reflectutil.Path, msg protoreflect.Message, processors []FieldProcessor) Results {
	ret := make(Results, len(processors))
	plan := makePlan(msg.Descriptor(), processors)

	type accumulation struct {
		recurseAttr
		procs    []FieldProcessor
		procIdxs []int
	}
	acc := accumulation{
		procs:    make([]FieldProcessor, 0, len(processors)),
		procIdxs: make([]int, 0, len(processors)),
	}
	resetAcc := func() {
		acc.recurseAttr = recurseNone
		acc.procs = acc.procs[:0]
		acc.procIdxs = acc.procIdxs[:0]
	}

	plan.each(func(field protoreflect.FieldDescriptor, items []planItem) {
		resetAcc()

		var copiedFieldPath reflectutil.Path

		for _, item := range items {
			proc := processors[item.processorIdx]

			if acc.recurseAttr.update(item.recurseAttr) {
				acc.procs = append(acc.procs, processors[item.processorIdx])
				acc.procIdxs = append(acc.procIdxs, item.processorIdx)
			}

			if item.applies(msg.Has(field)) {
				if applyResult := proc.Process(field, msg); applyResult != nil {
					if copiedFieldPath == nil {
						copiedFieldPath = make(reflectutil.Path, len(path)+1)
						copy(copiedFieldPath, path)
						copiedFieldPath[len(path)] = reflectutil.MustMakePathItem(field)
					}
					applyResult.Path = copiedFieldPath

					ret[item.processorIdx] = append(ret[item.processorIdx], *applyResult)
				}
			}
		}

		if acc.recurseAttr != recurseNone {
			recursePath := append(path, reflectutil.MustMakePathItem(field))

			switch acc.recurseAttr {
			case recurseRepeated:
				lst := msg.Get(field).List()
				for i := 0; i < lst.Len(); i++ {
					for procInnerIdx, rslts := range fieldsImpl(append(recursePath, reflectutil.MustMakePathItem(i)), lst.Get(i).Message(), acc.procs) {
						procIdx := acc.procIdxs[procInnerIdx]
						ret[procIdx] = append(ret[procIdx], rslts...)
					}
				}

			case recurseOne:
				if msg.Has(field) {
					for procInnerIdx, rslts := range fieldsImpl(recursePath, msg.Get(field).Message(), acc.procs) {
						procIdx := acc.procIdxs[procInnerIdx]
						ret[procIdx] = append(ret[procIdx], rslts...)
					}
				}

			default:
				if !acc.recurseAttr.isMap() {
					panic("impossible")
				}

				reflectutil.MapRangeSorted(msg.Get(field).Map(), acc.recurseAttr.mapKeyKind(), func(mk protoreflect.MapKey, v protoreflect.Value) bool {
					for procInnerIdx, rslts := range fieldsImpl(append(recursePath, reflectutil.MustMakePathItem(mk)), v.Message(), acc.procs) {
						procIdx := acc.procIdxs[procInnerIdx]
						ret[procIdx] = append(ret[procIdx], rslts...)
					}
					return true
				})
			}
		}
	})

	return ret
}

// Fields recursively processes the fields of `msg` with the given sequence of
// FieldProcessors.
func Fields(msg proto.Message, processors ...FieldProcessor) (ret Results) {
	// 32 is a guess at how deep the Path could get.
	//
	// There's really no way to know ahead of time (since proto messages could
	// have a recursive structure, allowing the expression of trees, etc.)
	return fieldsImpl(make(reflectutil.Path, 0, 32), msg.ProtoReflect(), processors)
}
