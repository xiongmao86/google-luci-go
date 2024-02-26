// Copyright 2015 The LUCI Authors.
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

package memory

import (
	"bytes"
	"errors"
	"fmt"

	"go.chromium.org/luci/common/data/cmpbin"
	"go.chromium.org/luci/common/data/stringset"

	ds "go.chromium.org/luci/gae/service/datastore"
)

// noResultsIterator is ds.RawIterator representing empty list of results.
type noResultsIterator struct{}

func (noResultsIterator) Next() (*ds.Key, ds.PropertyMap, error) { return nil, nil, ds.Stop }
func (noResultsIterator) Cursor() (ds.Cursor, error)             { return nil, nil }

// erroringIterator is ds.RawIterator returning the given error.
type erroringIterator struct{ err error }

func (it erroringIterator) Next() (*ds.Key, ds.PropertyMap, error) { return nil, nil, it.err }
func (it erroringIterator) Cursor() (ds.Cursor, error)             { return nil, it.err }

type queryStrategy interface {
	// handle decides what to do with a fetched entity before passing it to the
	// user callback.
	//   - rawData is the slice of encoded Properties from the index row
	//     (correctly de-inverted).
	//   - decodedProps is the slice of decoded Properties from the index row
	// It returns (true, pmap) to proceed with this entity or (false, nil) to skip
	// it. pmap may be nil for keys-only queries.
	handle(rawData [][]byte, decodedProps []ds.Property) (ok bool, pmap ds.PropertyMap)
}

type projectionLookup struct {
	suffixIndex  int
	propertyName string
}

type projectionStrategy struct {
	project  []projectionLookup
	distinct stringset.Set
}

func newProjectionStrategy(fq *ds.FinalizedQuery, rq *reducedQuery) queryStrategy {
	proj := fq.Project()

	projectionLookups := make([]projectionLookup, len(proj))
	for i, prop := range proj {
		projectionLookups[i].propertyName = prop
		lookupErr := fmt.Errorf("planning a strategy for an unfulfillable query?")
		for j, col := range rq.suffixFormat {
			if col.Property == prop {
				projectionLookups[i].suffixIndex = j
				lookupErr = nil
				break
			}
		}
		impossible(lookupErr)
	}
	ret := &projectionStrategy{project: projectionLookups}
	if fq.Distinct() {
		ret.distinct = stringset.New(0)
	}
	return ret
}

func (s *projectionStrategy) handle(rawData [][]byte, decodedProps []ds.Property) (bool, ds.PropertyMap) {
	projectedRaw := [][]byte(nil)
	if s.distinct != nil {
		projectedRaw = make([][]byte, len(decodedProps))
	}
	pmap := make(ds.PropertyMap, len(s.project))
	for i, p := range s.project {
		if s.distinct != nil {
			projectedRaw[i] = rawData[p.suffixIndex]
		}
		pmap[p.propertyName] = decodedProps[p.suffixIndex]
	}
	if s.distinct != nil {
		if !s.distinct.Add(string(cmpbin.ConcatBytes(projectedRaw...))) {
			return false, nil
		}
	}
	return true, pmap
}

type keysOnlyStrategy struct {
	dedup stringset.Set
}

func (s *keysOnlyStrategy) handle(rawData [][]byte, _ []ds.Property) (bool, ds.PropertyMap) {
	return s.dedup.Add(string(rawData[len(rawData)-1])), nil
}

type normalStrategy struct {
	kc    ds.KeyContext
	head  memCollection
	dedup stringset.Set
}

func newNormalStrategy(kc ds.KeyContext, head memStore) queryStrategy {
	coll := head.GetCollection("ents:" + kc.Namespace)
	if coll == nil {
		return nil
	}
	return &normalStrategy{kc, coll, stringset.New(0)}
}

func (s *normalStrategy) handle(rawData [][]byte, _ []ds.Property) (bool, ds.PropertyMap) {
	rawKey := rawData[len(rawData)-1]
	if !s.dedup.Add(string(rawKey)) {
		return false, nil
	}

	rawEnt := s.head.Get(rawKey)
	if rawEnt == nil {
		// entity doesn't exist at head
		return false, nil
	}
	pm, err := ds.Deserializer{KeyContext: s.kc}.PropertyMap(bytes.NewBuffer(rawEnt))
	memoryCorruption(err)

	return true, pm
}

func pickQueryStrategy(fq *ds.FinalizedQuery, rq *reducedQuery, head memStore) queryStrategy {
	if fq.KeysOnly() {
		return &keysOnlyStrategy{stringset.New(0)}
	}
	if len(fq.Project()) > 0 {
		return newProjectionStrategy(fq, rq)
	}
	return newNormalStrategy(rq.kc, head)
}

func parseSuffix(aid, ns string, suffixFormat []ds.IndexColumn, suffix []byte, count int) (raw [][]byte, decoded []ds.Property) {
	buf := cmpbin.Invertible(bytes.NewBuffer(suffix))
	decoded = make([]ds.Property, len(suffixFormat))
	raw = make([][]byte, len(suffixFormat))

	err := error(nil)
	kc := ds.MkKeyContext(aid, ns)
	for i := range decoded {
		if count >= 0 && i >= count {
			break
		}
		needInvert := suffixFormat[i].Descending

		buf.SetInvert(needInvert)
		decoded[i], err = ds.Deserializer{KeyContext: kc}.Property(buf)
		memoryCorruption(err)

		offset := len(suffix) - buf.Len()
		raw[i] = suffix[:offset]
		suffix = suffix[offset:]
		if needInvert {
			raw[i] = cmpbin.InvertBytes(raw[i])
		}
	}

	return
}

func countQuery(fq *ds.FinalizedQuery, kc ds.KeyContext, isTxn bool, idx, head memStore) (ret int64, err error) {
	if len(fq.Project()) == 0 && !fq.KeysOnly() {
		fq, err = fq.Original().KeysOnly(true).Finalize()
		if err != nil {
			return
		}
	}
	err = executeQuery(fq, kc, isTxn, idx, head, func(_ *ds.Key, _ ds.PropertyMap, _ ds.CursorCB) error {
		ret++
		return nil
	})
	return
}

func exhaustIterator(it ds.RawIterator, cb ds.RawRunCB) error {
	for {
		key, pmap, err := it.Next()
		switch {
		case err == ds.Stop:
			return nil
		case err != nil:
			return err
		}

		// TODO(vadimsh): This closure exists exclusively to reproduce the behavior
		// of the cursor callback that the existing RunMulti implementation
		// incorrectly depends on. Without this closure, tests fail the same way
		// they fail when using production datastore backend.
		cursor, err := it.Cursor()
		cursorCB := func() (ds.Cursor, error) { return cursor, err }

		if err = cb(key, pmap, cursorCB); err != nil {
			return err
		}
	}
}

var errNoNamespaceCursors = errors.New("cursors not supported for __namespace__ query")

type namespaceIterator struct {
	namespaces []string
	idx        int
	hasLimit   bool
	limit      int32
	kc         ds.KeyContext
}

func (it *namespaceIterator) Next() (*ds.Key, ds.PropertyMap, error) {
	if it.idx >= len(it.namespaces) {
		return nil, nil, ds.Stop
	}

	if it.hasLimit {
		if it.limit <= 0 {
			return nil, nil, ds.Stop
		}
		it.limit--
	}

	var key *ds.Key
	if ns := it.namespaces[it.idx]; ns != "" {
		key = it.kc.MakeKey("__namespace__", ns)
	} else {
		// Datastore uses an id of 1 to indicate the default namespace in its
		// metadata API.
		key = it.kc.MakeKey("__namespace__", 1)
	}

	it.idx++
	return key, nil, nil
}

func (it *namespaceIterator) Cursor() (ds.Cursor, error) {
	return nil, errNoNamespaceCursors
}

func namespaceQueryIterator(fq *ds.FinalizedQuery, kc ds.KeyContext, head memStore) ds.RawIterator {
	// these objects have no properties, so any filters on properties cause an
	// empty result.
	if len(fq.EqFilters()) > 0 ||
		len(fq.InFilters()) > 0 ||
		len(fq.Project()) > 0 ||
		len(fq.Orders()) > 1 {
		return noResultsIterator{}
	}
	if !(fq.IneqFilterProp() == "" || fq.IneqFilterProp() == "__key__") {
		return noResultsIterator{}
	}

	if start, end := fq.Bounds(); !(start == nil && end == nil) {
		return erroringIterator{err: errNoNamespaceCursors}
	}

	offset, _ := fq.Offset()
	limit, hasLimit := fq.Limit()

	kc.Namespace = ""
	return &namespaceIterator{
		namespaces: namespaces(head),
		idx:        int(offset),
		hasLimit:   hasLimit,
		limit:      limit,
		kc:         kc,
	}
}

type entityQueryIterator struct {
	miter        *multiIterator
	rq           *reducedQuery
	strategy     queryStrategy
	kc           ds.KeyContext
	offset       int32
	limit        int32
	hasLimit     bool
	cursorPrefix []byte
	suffix       []byte
	done         bool
}

func (it *entityQueryIterator) Next() (*ds.Key, ds.PropertyMap, error) {
	for {
		if it.done {
			return nil, nil, ds.Stop
		}

		suffix, done := it.miter.next()
		if done {
			it.done = true
			return nil, nil, ds.Stop
		}
		it.suffix = suffix

		rawData, decodedProps := parseSuffix(
			it.kc.AppID,
			it.kc.Namespace,
			it.rq.suffixFormat,
			it.suffix,
			-1,
		)

		keyProp := decodedProps[len(decodedProps)-1]
		if keyProp.Type() != ds.PTKey {
			impossible(fmt.Errorf("decoded index row doesn't end with a Key: %#v", keyProp))
		}

		key := keyProp.Value().(*ds.Key)
		if key.LastTok().Kind == "__entity_group__" {
			// These are internal entities and so shouldn't count to user-observable
			// offset/limit. Real datastore doesn't include these in query output
			// (they are 'synthetic' entities), but we store them in the main table.
			continue
		}

		if it.offset > 0 {
			it.offset--
			continue
		}

		if it.hasLimit {
			if it.limit <= 0 {
				continue
			}
			it.limit--
		}

		if ok, pmap := it.strategy.handle(rawData, decodedProps); ok {
			return key, pmap, nil
		}
	}
}

func (it *entityQueryIterator) Cursor() (ds.Cursor, error) {
	if it.cursorPrefix == nil {
		buf := &bytes.Buffer{}
		_, err := cmpbin.WriteUint(buf, uint64(len(it.rq.suffixFormat)))
		memoryCorruption(err)

		for _, col := range it.rq.suffixFormat {
			err := ds.Serialize.IndexColumn(buf, col)
			memoryCorruption(err)
		}
		it.cursorPrefix = buf.Bytes()
	}
	// TODO(riannucci): Do we need to decrement suffix instead of increment
	// if we're sorting by __key__ DESCENDING?
	return queryCursor(cmpbin.ConcatBytes(it.cursorPrefix, increment(it.suffix))), nil
}

func queryIterator(fq *ds.FinalizedQuery, kc ds.KeyContext, isTxn bool, idx, head memStore) (ds.RawIterator, error) {
	rq, err := reduce(fq, kc, isTxn)
	if err == ds.ErrNullQuery {
		return noResultsIterator{}, nil
	}
	if err != nil {
		return nil, err
	}

	if rq.kind == "__namespace__" {
		return namespaceQueryIterator(fq, kc, head), nil
	}

	idxs, err := getIndexes(rq, idx)
	if err == ds.ErrNullQuery {
		return noResultsIterator{}, nil
	}
	if err != nil {
		return nil, err
	}

	strategy := pickQueryStrategy(fq, rq, head)
	if strategy == nil {
		// e.g. the normalStrategy found that there were NO entities in the current
		// namespace.
		return noResultsIterator{}, nil
	}

	offset, _ := fq.Offset()
	limit, hasLimit := fq.Limit()

	return &entityQueryIterator{
		miter:    newMultiIterator(idxs),
		rq:       rq,
		strategy: strategy,
		kc:       kc,
		offset:   offset,
		limit:    limit,
		hasLimit: hasLimit,
	}, nil
}

func executeQuery(fq *ds.FinalizedQuery, kc ds.KeyContext, isTxn bool, idx, head memStore, cb ds.RawRunCB) error {
	iter, err := queryIterator(fq, kc, isTxn, idx, head)
	if err != nil {
		return err
	}
	return exhaustIterator(iter, cb)
}
