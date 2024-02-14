// Copyright 2020 The LUCI Authors.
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

package datastore

import (
	"bytes"
	"context"
	"sort"

	"golang.org/x/sync/errgroup"

	"go.chromium.org/luci/common/data/cmpbin"
)

// queryIterator is an iterator for datastore query results.
type queryIterator struct {
	order                 []IndexColumn
	currentQueryResult    *rawQueryResult
	itemCh                chan *rawQueryResult
	done                  bool
	currentItemOrderCache string          // lazy loading (loaded when `CurrentItemOrder()` is call).
	finalizedQuery        *FinalizedQuery // For use in determining which cursor callback is being called
}

// startQueryIterator starts to run the given query and return the iterator for
// query results.
func startQueryIterator(ctx context.Context, eg *errgroup.Group, fq *FinalizedQuery) *queryIterator {
	qi := &queryIterator{
		order:          fq.Orders(),
		itemCh:         make(chan *rawQueryResult),
		finalizedQuery: fq, // Save query for later
	}

	eg.Go(func() (err error) {
		defer func() { qi.itemCh <- &rawQueryResult{err: err} }()
		return Raw(ctx).Run(fq, func(k *Key, pm PropertyMap, cursorCB CursorCB) error {
			if k == nil { // we use `key == nil` as an indicator of the last message
				panic("impossible per Run contract")
			}
			// Do not even attempt to write to `qi.itemCh` if the context is already
			// done. Note that if multiple cases of select {...} are ready at the same
			// time, Go chooses one randomly to proceed. We don't want that if the
			// context is already done.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case qi.itemCh <- &rawQueryResult{
				key:      k,
				data:     pm,
				cursorCB: cursorCB,
			}:
				return nil
			}
		})
	})

	return qi
}

// CurrentItem returns the current query result.
//
// Returns nils if the iterator has reached its end.
func (qi *queryIterator) CurrentItem() (*Key, PropertyMap, CursorCB) {
	if qi.currentQueryResult == nil {
		return nil, PropertyMap{}, nil
	}
	return qi.currentQueryResult.key, qi.currentQueryResult.data, qi.currentQueryResult.cursorCB
}

// CurrentItemKey returns a serialized current item key.
//
// Returns "" if the iterator has reached its end.
func (qi *queryIterator) CurrentItemKey() string {
	if qi.currentQueryResult == nil || qi.currentQueryResult.key == nil {
		return ""
	}
	return string(Serialize.ToBytes(qi.currentQueryResult.key))
}

// Query returns the query that produced this iterator
func (qi *queryIterator) FinalizedQuery() *FinalizedQuery {
	return qi.finalizedQuery
}

// CurrentItemOrder returns a serialized representation of properties used for
// ordering the results.
//
// Such strings are directly comparable to one another.
func (qi *queryIterator) CurrentItemOrder() string {
	if qi.currentItemOrderCache != "" {
		return qi.currentItemOrderCache
	}

	if qi.currentQueryResult == nil {
		return ""
	}

	invBuf := cmpbin.Invertible(&bytes.Buffer{})
	for _, column := range qi.order {
		invBuf.SetInvert(column.Descending)
		if column.Property == "__key__" {
			panicIf(Serialize.Key(invBuf, qi.currentQueryResult.key))
			continue
		}
		columnData := qi.currentQueryResult.data[column.Property].Slice()
		sort.Sort(columnData)
		if column.Descending {
			panicIf(Serialize.Property(invBuf, columnData[columnData.Len()-1]))
		} else {
			panicIf(Serialize.Property(invBuf, columnData[0]))
		}
	}
	qi.currentItemOrderCache = invBuf.String()
	return qi.currentItemOrderCache
}

// Next iterates to the next item and puts it into currentQueryResult.
//
// Note: call Next() before calling any CurrentItemXXX functions to get the
// right results.
//
// If the iterator has finished running returns done == true and an error
// (if the iterator finished due to an error). The error may be a context error
// if the root context was canceled or has expired.
func (qi *queryIterator) Next() (done bool, err error) {
	if qi.itemCh == nil {
		panic("item channel for queryIterator is not properly initiated")
	}
	if !qi.done {
		qi.currentQueryResult = <-qi.itemCh
		qi.currentItemOrderCache = ""
		qi.done = qi.currentQueryResult.key == nil
	}
	return qi.done, qi.currentQueryResult.err
}

// rawQueryResult captures the result from raw datastore query snapshot.
type rawQueryResult struct {
	key      *Key
	data     PropertyMap
	err      error
	cursorCB CursorCB
}
