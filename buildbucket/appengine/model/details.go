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

package model

import (
	"bytes"
	"compress/zlib"
	"context"
	"io/ioutil"
	"strconv"

	"go.chromium.org/luci/common/sync/parallel"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/gae/service/datastore"

	pb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/buildbucket/protoutil"
)

// maxPropertySize is the maximum property size. Any properties larger than it
// should be chunked into multiple entities to fit the Datastore size limit.
// This value is smaller than the real Datastore limit (1048487 bytes) in order
// to give some headroom.
const maxPropertySize = 1000 * 1000

// defaultStructValues defaults nil or empty values inside the given
// structpb.Struct. Needed because structpb.Value cannot be marshaled to JSON
// unless there is a kind set.
func defaultStructValues(s *structpb.Struct) {
	for k, v := range s.GetFields() {
		switch {
		case v == nil:
			s.Fields[k] = &structpb.Value{
				Kind: &structpb.Value_NullValue{},
			}
		case v.Kind == nil:
			v.Kind = &structpb.Value_NullValue{}
		case v.GetStructValue() != nil:
			defaultStructValues(v.GetStructValue())
		}
	}
}

// BuildInfra is a representation of a build proto's infra field
// in the datastore.
type BuildInfra struct {
	_kind string `gae:"$kind,BuildInfra"`
	// ID is always 1 because only one such entity exists.
	ID int `gae:"$id,1"`
	// Build is the key for the build this entity belongs to.
	Build *datastore.Key `gae:"$parent"`
	// Proto is the pb.BuildInfra proto representation of the infra field.
	Proto *pb.BuildInfra `gae:"infra,legacy"`
}

var _ datastore.PropertyLoadSaver = (*BuildInfra)(nil)

// Load implements datastore.PropertyLoadSaver in order to apply
// defaultStructValues to bi.Proto.
func (bi *BuildInfra) Load(pm datastore.PropertyMap) error {
	if err := datastore.GetPLS(bi).Load(pm); err != nil {
		return err
	}
	if bi.Proto.GetBuildbucket() != nil {
		defaultStructValues(bi.Proto.Buildbucket.RequestedProperties)
	}
	return nil
}

// Save implements datastore.PropertyLoadSaver
func (bi *BuildInfra) Save(withMeta bool) (datastore.PropertyMap, error) {
	return datastore.GetPLS(bi).Save(withMeta)
}

// BuildInputProperties is a representation of a build proto's input field's
// properties field in the datastore.
type BuildInputProperties struct {
	_kind string `gae:"$kind,BuildInputProperties"`
	// ID is always 1 because only one such entity exists.
	ID int `gae:"$id,1"`
	// Build is the key for the build this entity belongs to.
	Build *datastore.Key `gae:"$parent"`
	// Proto is the structpb.Struct representation of the properties field.
	Proto *structpb.Struct `gae:"properties,legacy"`
}

// BuildOutputProperties is a representation of a build proto's output field's
// properties field in the datastore.
//
// Note: avoid directly access to BuildOutputProperties via datastore.Get and
// datastore.Put, as it may be chunked if it exceeds maxPropertySize.
// Please always use *BuildOutputProperties.Get and *BuildOutputProperties.Put.
type BuildOutputProperties struct {
	_kind string `gae:"$kind,BuildOutputProperties"`
	// ID is always 1 because only one such entity exists.
	ID int `gae:"$id,1"`
	// Build is the key for the build this entity belongs to.
	Build *datastore.Key `gae:"$parent"`
	// Proto is the structpb.Struct representation of the properties field.
	Proto *structpb.Struct `gae:"properties,legacy"`

	// ChunkCount indicates how many chunks this Proto is splitted into.
	ChunkCount int `gae:"chunk_count,noindex"`
}

// OutputPropertiesKey returns a datastore key of a BuildOutputProperties.
func OutputPropertiesKey(ctx context.Context, buildID int64) *datastore.Key {
	return datastore.KeyForObj(ctx, &BuildOutputProperties{
		ID:    1,
		Build: datastore.KeyForObj(ctx, &Build{ID: buildID}),
	})
}

// PropertyChunk stores a chunk of serialized BuildOutputProperties.Proto bytes.
// In the future, it may expand to buildInputProperties.
type PropertyChunk struct {
	_kind string `gae:"$kind,PropertyChunk"`
	// ID derives from BuildOutputProperties.ChunkCount, and follow the format of
	// "BuildOutputProperties<ith_chunk>"
	ID string `gae:"$id"`
	// The BuildOutputProperties entity that this entity belongs to.
	Parent *datastore.Key `gae:"$parent"`

	// chunked bytes
	Bytes []byte `gae:"chunk,noindex"`
}

// putPropChunks splits BuildOutputProperties into chunks and put into datastore
// if necessary. It will mutate bo.ChunkCount.
func (bo *BuildOutputProperties) putPropChunks(c context.Context) (bool, error) {
	if bo == nil || bo.Proto == nil || bo.Build == nil {
		return false, nil
	}
	propBytes, err := proto.Marshal(bo.Proto)
	if err != nil {
		return false, errors.Annotate(err, "failed to marshal build output properties").Err()
	}
	if len(propBytes) <= maxPropertySize {
		// No need to split into chunks.
		return false, nil
	}

	// to round up the result of integer division.
	count := (len(propBytes) + maxPropertySize - 1) / maxPropertySize
	chunks := make([]*PropertyChunk, count)
	pk := OutputPropertiesKey(c, bo.Build.IntID())
	for i := 0; i < count; i++ {
		idxStart := i * maxPropertySize
		idxEnd := idxStart + maxPropertySize
		if idxEnd > len(propBytes) {
			idxEnd = len(propBytes)
		}

		chunks[i] = &PropertyChunk{
			ID:     "BuildOutputProperties" + strconv.Itoa(i),
			Parent: pk,
			Bytes:  propBytes[idxStart:idxEnd],
		}
	}
	if err := datastore.Put(c, chunks); err != nil {
		return false, errors.Annotate(err, "failed to put outputProperties' chunks into datastore").Err()
	}
	bo.ChunkCount = count
	return true, nil
}

// getPropChunks fetch chunks and assemble them into bo.Proto. It will reset
// bo.ChunkCount to 0.
func (bo *BuildOutputProperties) getPropChunks(c context.Context) error {
	chunks := make([]*PropertyChunk, bo.ChunkCount)
	pk := OutputPropertiesKey(c, bo.Build.IntID())
	for i := 0; i < bo.ChunkCount; i++ {
		chunks[i] = &PropertyChunk{
			ID:     "BuildOutputProperties" + strconv.Itoa(i),
			Parent: pk,
		}
	}
	if err := datastore.Get(c, chunks); err != nil {
		return errors.Annotate(err, "failed to fetch outputProperties' chunks from datastore").Err()
	}

	var propBytes []byte
	for _, chunk := range chunks {
		propBytes = append(propBytes, chunk.Bytes...)
	}
	bo.Proto = &structpb.Struct{}
	if err := proto.Unmarshal(propBytes, bo.Proto); err != nil {
		return errors.Annotate(err, "failed to unmarshal outputProperties' chunks").Err()
	}
	bo.ChunkCount = 0
	return nil
}

// Get is wrapper of datastore.Get(ctx, bo) to properly handle large properties.
func (bo *BuildOutputProperties) Get(c context.Context) error {
	if bo == nil || bo.Build == nil {
		return nil
	}
	if err := datastore.Get(c, bo); err != nil {
		return err
	}
	if bo.ChunkCount == 0 {
		return nil
	}
	return bo.getPropChunks(c)
}

func GetMultiOutputProperties(c context.Context, props ...*BuildOutputProperties) error {
	nWorkers := 128
	if len(props) < nWorkers {
		nWorkers = len(props)
	}

	err := parallel.WorkPool(nWorkers, func(work chan<- func() error) {
		for _, prop := range props {
			prop := prop
			if prop == nil || prop.Build == nil {
				continue
			}
			work <- func() error {
				return prop.Get(c)
			}
		}
	})
	return err
}

// Put is wrapper of datastore.Put(ctx, bo) to properly handle large properties.
func (bo *BuildOutputProperties) Put(c context.Context) error {
	if bo == nil || bo.Build == nil {
		return nil
	}

	isChunked, err := bo.putPropChunks(c)
	if err != nil {
		return err
	}
	prop := bo.Proto
	if isChunked {
		bo.Proto = nil
	}
	if err := datastore.Put(c, bo); err != nil {
		return err
	}
	bo.Proto = prop
	return nil
}

// BuildStepsMaxBytes is the maximum length of BuildSteps.Bytes. If Bytes
// exceeds this maximum, this package will try to compress it, setting IsZipped
// accordingly, but if this length is still exceeded it's an error to write
// such entities to the datastore. Use FromProto to ensure this maximum is
// respected.
const BuildStepsMaxBytes = 1e6

// BuildSteps is a representation of a build proto's steps field
// in the datastore.
type BuildSteps struct {
	_kind string `gae:"$kind,BuildSteps"`
	// ID is always 1 because only one such entity exists.
	ID int `gae:"$id,1"`
	// Build is the key for the build this entity belongs to.
	Build *datastore.Key `gae:"$parent"`
	// IsZipped indicates whether or not Bytes is zlib compressed.
	// Use ToProto to ensure this compression is respected.
	IsZipped bool `gae:"step_container_bytes_zipped,noindex"`
	// Bytes is the pb.Build proto representation of the build proto where only steps is set.
	// IsZipped determines whether this value is compressed or not.
	Bytes []byte `gae:"steps,noindex"`
}

// CancelIncomplete marks any incomplete steps as cancelled, returning whether
// at least one step was cancelled. The caller is responsible for writing the
// entity to the datastore if any steps were cancelled. This entity will not be
// mutated if an error occurs.
func (s *BuildSteps) CancelIncomplete(ctx context.Context, now *timestamppb.Timestamp) (bool, error) {
	stp, err := s.ToProto(ctx)
	if err != nil {
		return false, err
	}
	changed := false
	for _, s := range stp {
		if !protoutil.IsEnded(s.Status) {
			s.EndTime = now
			s.Status = pb.Status_CANCELED
			changed = true
		}
	}
	if changed {
		if err := s.FromProto(stp); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// FromProto overwrites the current []*pb.Step representation of these steps.
// The caller is responsible for writing the entity to the datastore. This
// entity will not be mutated if an error occurs.
func (s *BuildSteps) FromProto(stp []*pb.Step) error {
	b, err := proto.Marshal(&pb.Build{
		Steps: stp,
	})
	if err != nil {
		return errors.Annotate(err, "failed to marshal").Err()
	}
	if len(b) <= BuildStepsMaxBytes {
		s.Bytes = b
		s.IsZipped = false
		return nil
	}
	buf := &bytes.Buffer{}
	w := zlib.NewWriter(buf)
	if _, err := w.Write(b); err != nil {
		return errors.Annotate(err, "error zipping").Err()
	}
	if err := w.Close(); err != nil {
		return errors.Annotate(err, "error closing writer").Err()
	}
	s.Bytes = buf.Bytes()
	s.IsZipped = true
	return nil
}

// ToProto returns the []*pb.Step representation of these steps.
func (s *BuildSteps) ToProto(ctx context.Context) ([]*pb.Step, error) {
	b := s.Bytes
	if s.IsZipped {
		r, err := zlib.NewReader(bytes.NewReader(s.Bytes))
		if err != nil {
			return nil, errors.Annotate(err, "error creating reader for %q", datastore.KeyForObj(ctx, s)).Err()
		}
		b, err = ioutil.ReadAll(r)
		if err != nil {
			return nil, errors.Annotate(err, "error reading %q", datastore.KeyForObj(ctx, s)).Err()
		}
		if err := r.Close(); err != nil {
			return nil, errors.Annotate(err, "error closing reader for %q", datastore.KeyForObj(ctx, s)).Err()
		}
	}
	p := &pb.Build{}
	if err := proto.Unmarshal(b, p); err != nil {
		return nil, errors.Annotate(err, "error unmarshalling %q", datastore.KeyForObj(ctx, s)).Err()
	}
	return p.Steps, nil
}
