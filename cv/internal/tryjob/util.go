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

package tryjob

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/cv/internal/common"
)

// LoadTryjobsByIDs loads the tryjobs with the given ids from datastore.
func LoadTryjobsByIDs(ctx context.Context, ids []common.TryjobID) ([]*Tryjob, error) {
	tryjobs := make([]*Tryjob, len(ids))
	for i, tjid := range ids {
		tryjobs[i] = &Tryjob{ID: tjid}
	}
	err := datastore.Get(ctx, tryjobs)
	switch merr, ok := err.(errors.MultiError); {
	case err == nil:
		return tryjobs, nil
	case ok:
		for i, err := range merr {
			if err == datastore.ErrNoSuchEntity {
				return nil, errors.Reason("tryjob %d not found in datastore", ids[i]).Err()
			}
		}
		count, err := merr.Summary()
		return nil, errors.Annotate(err, "failed to load %d out of %d tryjobs", count, len(ids)).Tag(transient.Tag).Err()
	default:
		return nil, errors.Annotate(err, "failed to load tryjobs").Tag(transient.Tag).Err()
	}
}

// LoadTryjobsMapByIDs get a map of tryjobs with the given ids from datastore.
func LoadTryjobsMapByIDs(ctx context.Context, ids []common.TryjobID) (map[common.TryjobID]*Tryjob, error) {
	switch tryjobs, err := LoadTryjobsByIDs(ctx, ids); {
	case err != nil:
		return nil, err
	default:
		tryjobMap := make(map[common.TryjobID]*Tryjob, len(ids))
		for _, tj := range tryjobs {
			tryjobMap[tj.ID] = tj
		}
		return tryjobMap, nil
	}
}

// SaveTryjobs save given tryjobs to the datastore.
//
// For newly created tryjob (i.e. Tryjob.ID == 0), this function will assign
// an internal ID and associate it with the given external ID.
//
// Must called in a transaction.
func SaveTryjobs(ctx context.Context, tryjobs []*Tryjob) error {
	if datastore.CurrentTransaction(ctx) == nil {
		panic("must be called in a transaction")
	}

	var newTryjobs []*Tryjob
	for _, tj := range tryjobs {
		if tj.ID == 0 {
			newTryjobs = append(newTryjobs, tj)
		}
	}

	if len(newTryjobs) == 0 { // handle all update cases
		if err := datastore.Put(ctx, tryjobs); err != nil {
			return errors.Annotate(err, "failed to save Tryjobs").Tag(transient.Tag).Err()
		}
	}

	// ensure the external id of new tryjobs doesn't map to any existing internal
	// ids.
	eids := make([]ExternalID, len(newTryjobs))
	for i, tj := range newTryjobs {
		eids[i] = tj.ExternalID
	}
	ids, err := Resolve(ctx, eids...)
	if err != nil {
		return err
	}
	for i, id := range ids {
		if id != 0 {
			return errors.Reason("external tryjob id %q has already mapped to internal id %d", eids[i], ids[i]).Err()
		}
	}
	// Assign new internal tryjob IDs and save.
	if err := datastore.AllocateIDs(ctx, newTryjobs); err != nil {
		return errors.Annotate(err, "allocating tryjob ids").Tag(transient.Tag).Err()
	}
	tjms := make([]*tryjobMap, len(newTryjobs))
	for i, tj := range newTryjobs {
		tjms[i] = &tryjobMap{
			ExternalID: tj.ExternalID,
			InternalID: tj.ID,
		}
	}

	if err := datastore.Put(ctx, tryjobs, tjms); err != nil {
		return errors.Annotate(err, "saving tryjobs and tryjobMaps").Tag(transient.Tag).Err()
	}
	return nil
}
