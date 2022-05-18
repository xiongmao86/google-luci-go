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

package process

import (
	"reflect"
	"sort"
	"sync"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// FieldProcessor allows processing a set of proto message fields in conjunction
// with the Fields() function.
//
// Typically FieldProcessor implementations will apply to fields with particular
// annotations, but a FieldProcessor can technically react to any field(s) that
// it wants to.
type FieldProcessor interface {
	// Called once per field per message PER PROCESS and the result is cached by
	// the TYPE NAME of this FieldProcessor (i.e. reflect.TypeOf).
	//
	// Returns the status of the field values this processor wants to Process.
	// `set` means this FieldProcessor should be called when the given field has
	// a value (i.e. protoreflect.Message.Has(field)), and `unset` means this
	// FieldProcessor should be called when the given field doesn't have a value
	// (i.e. !protoreflect.Message.Has(field)). It is valid to react to both.
	//
	// AppliesTo MUST NOT attempt to keep state. Each call to Fields() may have
	// different instances of the FieldProcessor, but the cache for AppliesTo
	// is global.
	AppliesTo(field protoreflect.FieldDescriptor) (set, unset bool)

	// Process will only be called on fields where AppliesTo already returned
	// true (for set, unset or both).
	//
	// Should return a non-nil Result if the FieldProcessor actually did
	// something. You do NOT need to set Result.Path; it will be overwritten by
	// the processing function.
	//
	// It is allowed for Process to mutate the value of `field` in `msg`, but
	// mutating other fields is undefined behavior.
	Process(field protoreflect.FieldDescriptor, msg protoreflect.Message) *Result
}

type fieldProcessorCacheKey struct {
	message       protoreflect.FullName
	processorPkg  string
	processorName string
}

type recurseAttrs struct {
	recurseOne      bool
	recurseRepeated bool
	recurseMap      bool
}

func (a *recurseAttrs) empty() bool {
	return !a.recurseOne && !a.recurseRepeated && !a.recurseMap
}

func (a *recurseAttrs) update(other recurseAttrs) bool {
	a.recurseOne = a.recurseOne || other.recurseOne
	a.recurseRepeated = a.recurseRepeated || other.recurseRepeated
	a.recurseMap = a.recurseMap || other.recurseMap
	return other.recurseOne || other.recurseRepeated || other.recurseMap
}

type processAttrs struct {
	appliesSet   bool
	appliesUnset bool
}

func (a *processAttrs) empty() bool {
	return !a.appliesSet && !a.appliesUnset
}

func (a *processAttrs) update(other processAttrs) bool {
	a.appliesSet = a.appliesSet || other.appliesSet
	a.appliesUnset = a.appliesUnset || other.appliesUnset
	return other.appliesSet || other.appliesUnset
}

type allAttrs struct {
	processAttrs
	recurseAttrs
}

func (a *allAttrs) update(other allAttrs) bool {
	hadProcess := a.processAttrs.update(other.processAttrs)
	hadRecurse := a.recurseAttrs.update(other.recurseAttrs)
	// NOTE: we don't do this inline so that we don't accidentally
	// short-circut fields which are processed AND recursed.
	return hadProcess || hadRecurse
}
func (a *allAttrs) empty() bool {
	return a.processAttrs.empty() && a.recurseAttrs.empty()
}

type fieldProcessorCacheValue struct {
	field protoreflect.FieldDescriptor
	allAttrs
}

type fieldProcessorCacheEntry []fieldProcessorCacheValue
type fieldProcessorCache map[fieldProcessorCacheKey]fieldProcessorCacheEntry

var globalFieldProcessorCache = fieldProcessorCache{}
var globalFieldProcessorCacheMu sync.Mutex

func setCacheEntryLocked(msg protoreflect.MessageDescriptor, processor FieldProcessor) (ret fieldProcessorCacheEntry) {
	procT := reflect.TypeOf(processor)
	key := fieldProcessorCacheKey{
		message:       msg.FullName(),
		processorPkg:  procT.PkgPath(),
		processorName: procT.Name(),
	}

	if entry, ok := globalFieldProcessorCache[key]; ok {
		return entry
	}

	fields := msg.Fields()
	for f := 0; f < fields.Len(); f++ {
		field := fields.Get(f)
		value := fieldProcessorCacheValue{
			field: field,
		}

		value.appliesSet, value.appliesUnset = processor.AppliesTo(field)

		if field.IsMap() {
			mapVal := field.MapValue()
			if mapVal.Kind() == protoreflect.MessageKind {
				value.recurseMap = len(setCacheEntryLocked(mapVal.Message(), processor)) > 0
			}
		} else if field.Kind() == protoreflect.MessageKind {
			recurse := len(setCacheEntryLocked(field.Message(), processor)) > 0
			if recurse {
				if field.IsList() {
					value.recurseRepeated = recurse
				} else {
					value.recurseOne = recurse
				}
			}
		}

		if !value.empty() {
			ret = append(ret, value)
		}
	}

	globalFieldProcessorCache[key] = ret

	return
}

// setCacheEntry will ensure that globalFieldProcessorCache is populated for
// `msg` for the given `processor`.
//
// Returns the entry for this message/processor combination.
func setCacheEntry(msg protoreflect.MessageDescriptor, processor FieldProcessor) (ret fieldProcessorCacheEntry) {
	globalFieldProcessorCacheMu.Lock()
	defer globalFieldProcessorCacheMu.Unlock()

	return setCacheEntryLocked(msg, processor)
}

// NOTE: `path` is only copied when a Result is recorded.
func fieldsImpl(path ProtoPath, msg protoreflect.Message, processors []FieldProcessor) Results {
	desc := msg.Descriptor()
	ret := make(Results, len(processors))

	type planItem struct {
		processor    FieldProcessor
		processorIdx int
		allAttrs
	}

	// []field -> processor -> attrs (we don't use `field` in the
	// fieldProcessorCacheValue).
	plan := map[protoreflect.FieldDescriptor][]planItem{}
	for idx, proc := range processors {
		for _, entry := range setCacheEntry(desc, proc) {
			item := planItem{processor: proc, processorIdx: idx}
			item.update(entry.allAttrs)
			plan[entry.field] = append(plan[entry.field], item)
		}
	}
	// Now we sort the plan by field number so that our results are deterministic.
	//
	// TODO: if there's an efficiency concern here, then plan could be made into
	// a slice which is kept sorted by field number.
	fields := make([]protoreflect.FieldDescriptor, 0, len(plan))
	for field := range plan {
		fields = append(fields, field)
	}
	sort.Slice(fields, func(i, j int) bool {
		return fields[i].Number() < fields[j].Number()
	})

	type accumulation struct {
		// at most one of the recurse values will be set
		recurseAttrs

		// this may include everything up to `processors`
		procs    []FieldProcessor
		procIdxs []int
	}

	for _, field := range fields {
		toDo := plan[field]
		acc := accumulation{}
		var copiedFieldPath ProtoPath

		for _, item := range toDo {
			proc := item.processor
			if acc.update(item.recurseAttrs) {
				acc.procs = append(acc.procs, proc)
				acc.procIdxs = append(acc.procIdxs, item.processorIdx)
			}

			var applyResult *Result
			has := msg.Has(field)
			if has && item.appliesSet {
				applyResult = proc.Process(field, msg)
			} else if !has && item.appliesUnset {
				applyResult = proc.Process(field, msg)
			}

			if applyResult != nil {
				if copiedFieldPath == nil {
					copiedFieldPath = make(ProtoPath, len(path)+1)
					copy(copiedFieldPath, path)
					copiedFieldPath[len(path)] = ProtoPathField{field}
				}
				applyResult.Path = copiedFieldPath

				ret[item.processorIdx] = append(ret[item.processorIdx], *applyResult)
			}
		}

		if !acc.empty() && len(acc.procs) > 0 {
			recursePath := append(path, ProtoPathField{field})

			if acc.recurseMap {
				msg.Get(field).Map().Range(func(mk protoreflect.MapKey, v protoreflect.Value) bool {
					for procInnerIdx, rslts := range fieldsImpl(append(recursePath, ProtoPathMapKey(mk)), v.Message(), acc.procs) {
						procIdx := acc.procIdxs[procInnerIdx]
						ret[procIdx] = append(ret[procIdx], rslts...)
					}
					return true
				})
			} else if acc.recurseOne {
				if msg.Has(field) {
					for procInnerIdx, rslts := range fieldsImpl(recursePath, msg.Get(field).Message(), acc.procs) {
						procIdx := acc.procIdxs[procInnerIdx]
						ret[procIdx] = append(ret[procIdx], rslts...)
					}
				}
			} else if acc.recurseRepeated {
				lst := msg.Get(field).List()
				for i := 0; i < lst.Len(); i++ {
					for procInnerIdx, rslts := range fieldsImpl(append(recursePath, ProtoPathListIdx(i)), lst.Get(i).Message(), acc.procs) {
						procIdx := acc.procIdxs[procInnerIdx]
						ret[procIdx] = append(ret[procIdx], rslts...)
					}
				}
			}
		}
	}

	return ret
}

// Fields recursively processes the fields of `msg` with the given sequence of
// FieldProcessors.
func Fields(msg proto.Message, processors ...FieldProcessor) (ret Results) {
	return fieldsImpl(make(ProtoPath, 0, 10), msg.ProtoReflect(), processors)
}
