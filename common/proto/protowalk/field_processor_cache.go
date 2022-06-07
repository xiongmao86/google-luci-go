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
	"fmt"
	"reflect"
	"sync"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// fieldProcessorCacheKey is the key for the global field processor cache
type fieldProcessorCacheKey struct {
	message       protoreflect.FullName
	processorPkg  string
	processorName string
}

// fieldProcessorCacheValue is a single cache value for the global field
// processor cache.
type fieldProcessorCacheValue struct {
	// field is the field 'tag number' in the proto message for the corresponding
	// field. We store this instead of the FieldDescriptor because it's only
	// 4 bytes, rather than a 16+byte interface.
	field protoreflect.FieldNumber

	// All cacheable attributes
	ProcessAttr
	recurseAttr
}

func init() {
	// Check to make sure that fieldProcessorCacheValue remains small.
	const expectedSize = 4 /*field*/ + 1 /*ProcessAttr*/ + 1 /*recurseAttr*/ + 2 /*padding*/
	if sz := reflect.TypeOf(fieldProcessorCacheValue{}).Size(); sz != expectedSize {
		panic(fmt.Sprintf(
			"fieldProcessorCacheValue has unexpected size %d (expected %d)", sz, expectedSize))
	}
}

// fieldProcessorCacheEntry corresponds to a single Message+FieldProcessor
// combination.
//
// Each value is the combined result of asking FieldProcessor.ShouldProcess on the
// field, plus any recursion attribute (if this field is a Message (single,
// repeated or map)) which recursively contains fields which need to be
// processed by this FieldProcessor.
//
// This is always kept ordered by field number, and is immutable.
type fieldProcessorCacheEntry []fieldProcessorCacheValue

// globalFieldProcessorCache maps (Message+FieldProcessor) combinations to
// a (possibly empty) slice which indicates which fields need to be processed
// and/or recursed by the FieldProcessor.
var globalFieldProcessorCache = map[fieldProcessorCacheKey]fieldProcessorCacheEntry{}
var globalFieldProcessorCacheMu sync.Mutex

// resetGlobalFieldProcessorCache is only used in tests.
func resetGlobalFieldProcessorCache() {
	globalFieldProcessorCacheMu.Lock()
	defer globalFieldProcessorCacheMu.Unlock()
	for k := range globalFieldProcessorCache {
		delete(globalFieldProcessorCache, k)
	}
}

// setCacheEntryLocked returns the fieldProcessorCacheEntry for this
// message/processor combination.
//
// This will either calculate and store the cache entry, or will return the
// already-cached entry.
//
// The caller MUST hold globalFieldProcessorCacheMu to call this function.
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
			field:       field.Number(),
			ProcessAttr: processor.ShouldProcess(field),
		}

		if !value.ProcessAttr.Valid() {
			panic(fmt.Errorf("(%T).ShouldProcess returned invalid ProcessAttr value: %d",
				processor, value.ProcessAttr))
		}

		if field.IsMap() {
			mapVal := field.MapValue()
			if mapVal.Kind() == protoreflect.MessageKind {
				if len(setCacheEntryLocked(mapVal.Message(), processor)) > 0 {
					switch field.MapKey().Kind() {
					case protoreflect.BoolKind:
						value.recurseAttr = recurseMapBool
					case protoreflect.Int32Kind, protoreflect.Int64Kind:
						value.recurseAttr = recurseMapInt
					case protoreflect.Uint32Kind, protoreflect.Uint64Kind:
						value.recurseAttr = recurseMapUint
					case protoreflect.StringKind:
						value.recurseAttr = recurseMapString
					}
				}
			}
		} else if field.Kind() == protoreflect.MessageKind {
			recurse := len(setCacheEntryLocked(field.Message(), processor)) > 0
			if recurse {
				if field.IsList() {
					value.recurseAttr = recurseRepeated
				} else {
					value.recurseAttr = recurseOne
				}
			}
		}

		if value.ProcessAttr != ProcessNever || value.recurseAttr != recurseNone {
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
