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
	"sync"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// FieldProcessor processes a proto message field.
type FieldProcessor interface {
	// Called once per field per message per process and the result is cached by
	// the type name of this FieldProcessor.
	//
	// `set` means this FieldProcessor should be called when the given field has
	// a value (i.e. protoreflect.Message.Has(field)), and `unset` means this
	// FieldProcessor should be called when the given field doesn't have a value
	// (i.e. !protoreflect.Message.Has(field)).
	//
	// AppliesTo MUST NOT attempt to keep state. Each call to Fields() may have
	// different instances of the FieldProcessor, but the cache for AppliesTo
	// is global, and keyed on the _type_ of the FieldProcessor (not this
	// particular instance)
	AppliesTo(field protoreflect.FieldDescriptor) (set, unset bool)

	// Process will only be called on fields where AppliesTo already returned
	// true.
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
	message   protoreflect.FullName
	processor reflect.Type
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
	return a.processAttrs.update(other.processAttrs) || a.recurseAttrs.update(other.recurseAttrs)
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

var globalFieldProcessorCache fieldProcessorCache
var globalFieldProcessorCacheMu sync.Mutex

func setCacheEntryLocked(msg protoreflect.MessageDescriptor, processor FieldProcessor) (ret fieldProcessorCacheEntry) {
	key := fieldProcessorCacheKey{
		message:   msg.FullName(),
		processor: reflect.TypeOf(processor),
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
	ret := Results{}

	type planItem struct {
		processor FieldProcessor
		allAttrs
	}

	// []field -> processor -> attrs (we don't use `field` in the
	// fieldProcessorCacheValue).
	plan := map[protoreflect.FieldDescriptor][]planItem{}
	for _, proc := range processors {
		for _, entry := range setCacheEntry(desc, proc) {
			item := planItem{processor: proc}
			item.update(entry.allAttrs)
			plan[entry.field] = append(plan[entry.field], item)
		}
	}

	type accumulation struct {
		// at most one of the recurse values will be set
		recurseAttrs

		// this may include everything up to `processors`
		procs []FieldProcessor
	}

	for field, toDo := range plan {
		acc := accumulation{}
		var copiedFieldPath ProtoPath

		for _, item := range toDo {
			proc := item.processor
			if acc.update(item.recurseAttrs) {
				acc.procs = append(acc.procs, proc)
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

				ret[proc] = append(ret[proc], *applyResult)
			}
		}

		if !acc.empty() {
			path = append(path, ProtoPathField{field})

			if acc.recurseMap {
				msg.Get(field).Map().Range(func(mk protoreflect.MapKey, v protoreflect.Value) bool {
					for fp, rslts := range fieldsImpl(append(path, ProtoPathMapKey(mk)), v.Message(), acc.procs) {
						ret[fp] = append(ret[fp], rslts...)
					}
					return true
				})
			} else if acc.recurseOne {
				if msg.Has(field) {
					for fp, rslts := range fieldsImpl(path, msg.Get(field).Message(), acc.procs) {
						ret[fp] = append(ret[fp], rslts...)
					}
				}
			} else if acc.recurseRepeated {
				lst := msg.Get(field).List()
				for i := 0; i < lst.Len(); i++ {
					for fp, rslts := range fieldsImpl(append(path, ProtoPathListIdx(i)), lst.Get(i).Message(), acc.procs) {
						ret[fp] = append(ret[fp], rslts...)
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
