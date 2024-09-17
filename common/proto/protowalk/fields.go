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
	"google.golang.org/protobuf/reflect/protoreflect"

	"go.chromium.org/luci/common/proto/reflectutil"
)

// fieldsImpl actually implements the Fields method, using `path` as context
// for the overall path through the proto message.
func (l DynamicWalker) fieldsImpl(path reflectutil.Path, msg protoreflect.Message, processors []FieldProcessor) map[FieldProcessor][]Result {
	ret := make(map[FieldProcessor][]Result, len(processors))
	plan := l.makePlan(msg.Descriptor(), processors)
	mergeResults := func(additional map[FieldProcessor][]Result) {
		for key, val := range additional {
			ret[key] = append(ret[key], val...)
		}
	}

	type accumulation struct {
		recurseAttr
		procs []FieldProcessor
	}

	plan.each(func(field protoreflect.FieldDescriptor, items []planItem) {
		acc := accumulation{
			procs: make([]FieldProcessor, 0, len(processors)),
		}

		var copiedFieldPath reflectutil.Path

		for _, item := range items {
			if acc.recurseAttr.set(item.recurseAttr) {
				acc.procs = append(acc.procs, item.processor)
			}

			if item.applies(msg.Has(field)) {
				if data, applied := item.processor.Process(field, msg); applied {
					if copiedFieldPath == nil {
						copiedFieldPath = make(reflectutil.Path, len(path)+1)
						copy(copiedFieldPath, path)
						copiedFieldPath[len(path)] = reflectutil.MustMakePathItem(field)
					}
					ret[item.processor] = append(ret[item.processor], Result{copiedFieldPath, data})
				}
			}
		}

		if acc.recurseAttr != recurseNone {
			recursePath := append(path, reflectutil.MustMakePathItem(field))

			switch acc.recurseAttr {
			case recurseRepeated:
				lst := msg.Get(field).List()
				for i := 0; i < lst.Len(); i++ {
					mergeResults(l.fieldsImpl(append(recursePath, reflectutil.MustMakePathItem(i)), lst.Get(i).Message(), acc.procs))
				}

			case recurseOne:
				if msg.Has(field) {
					mergeResults(l.fieldsImpl(recursePath, msg.Get(field).Message(), acc.procs))
				}

			default:
				if !acc.recurseAttr.isMap() {
					panic("impossible")
				}

				reflectutil.MapRangeSorted(msg.Get(field).Map(), acc.recurseAttr.mapKeyKind(), func(mk protoreflect.MapKey, v protoreflect.Value) bool {
					mergeResults(l.fieldsImpl(append(recursePath, reflectutil.MustMakePathItem(mk)), v.Message(), acc.procs))
					return true
				})
			}
		}
	})

	return ret
}
