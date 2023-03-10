// Copyright 2023 The LUCI Authors.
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

package longops

import (
	"context"
	"fmt"
	"time"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/retry"
	"go.chromium.org/luci/common/sync/dispatcher"
	"go.chromium.org/luci/common/sync/dispatcher/buffer"
)

type RetryAwareWorkPool[T any] struct {
	NumWorker    int
	WorkFn       func(T) error
	ShouldRetry  func(error) bool
	RetryFactory retry.Factory
}

type WorkResult[T any] struct {
	WorkItem    T
	Err         error
	SucceededAt time.Time
}

func (wr WorkResult[T]) HasAttemped() bool {
	return wr.Err == nil && wr.SucceededAt.IsZero()
}

type workItemWrapper[T any] struct {
	item  T
	index int
}

func (w *RetryAwareWorkPool[T]) Do(ctx context.Context, workItems []T) ([]WorkResult[T], error) {
	results := make([]WorkResult[T], len(workItems))
	for i, item := range workItems {
		results[i].WorkItem = item
	}
	dc, err := dispatcher.NewChannel(ctx, &dispatcher.Options{
		ErrorFn: func(_ *buffer.Batch, err error) (retry bool) {
			return w.ShouldRetry(err)
		},
		DropFn: dispatcher.DropFnQuiet,
		Buffer: buffer.Options{
			MaxLeases:     w.NumWorker,
			BatchItemsMax: 1,
			FullBehavior: &buffer.BlockNewItems{
				MaxItems: len(workItems),
			},
			Retry: w.RetryFactory,
		},
	}, func(data *buffer.Batch) error {
		wi, ok := data.Data[0].Item.(workItemWrapper[T])
		if !ok {
			panic(fmt.Errorf("unexpected batch data item %s", data.Data[0].Item))
		}
		result := &results[wi.index]
		result.Err = w.WorkFn(wi.item)
		if result.Err == nil {
			result.SucceededAt = clock.Now(ctx).UTC()
		}
		return result.Err
	})
	if err != nil {
		return nil, fmt.Errorf("unexpected failure when creating dispatcher channel: %s", err)
	}

	for i, item := range workItems {
		dc.C <- workItemWrapper[T]{index: i, item: item}
	}
	dc.Close()
	<-dc.DrainC
	return results, nil
}
