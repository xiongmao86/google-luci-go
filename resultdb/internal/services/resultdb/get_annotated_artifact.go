// Copyright 2024 The LUCI Authors.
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

package resultdb

import (
	"bytes"
	"context"
	"io"
	"strings"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/resultdb/internal/artifactcontent"
	"go.chromium.org/luci/resultdb/internal/artifacts"
	"go.chromium.org/luci/resultdb/internal/invocations"
	"go.chromium.org/luci/resultdb/internal/loganalysis"
	"go.chromium.org/luci/resultdb/internal/tracing"
	"go.chromium.org/luci/resultdb/pbutil"
	pb "go.chromium.org/luci/resultdb/proto/v1"
	"go.chromium.org/luci/server/span"
	"go.opentelemetry.io/otel/attribute"
	"google.golang.org/genproto/googleapis/bytestream"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func validateGetAnnotatedArtifactRequest(req *pb.GetArtifactRequest) error {
	if err := pbutil.ValidateArtifactName(req.Name); err != nil {
		return errors.Annotate(err, "name").Err()
	}

	return nil
}

// GetArtifact implements pb.ResultDBServer.
func (s *resultDBServer) GetAnnotatedArtifact(ctx context.Context, in *pb.GetArtifactRequest) (*pb.AnnotatedArtifact, error) {
	if err := verifyReadArtifactPermission(ctx, in.Name); err != nil {
		return nil, err
	}

	if err := validateGetAnnotatedArtifactRequest(in); err != nil {
		return nil, appstatus.BadRequest(err)
	}

	ctx, cancel := span.ReadOnlyTransaction(ctx)
	defer cancel()

	art, err := artifacts.Read(ctx, in.Name)
	if err != nil {
		return nil, err
	}

	invIDStr, testID, _, artifactID, _ := pbutil.ParseArtifactName(in.Name)
	realm, err := invocations.ReadRealm(ctx, invocations.ID(invIDStr))
	if err != nil {
		return nil, err
	}

	project, _, _ := strings.Cut(realm, ":")
	// TODO: This should take realm and variant hash.  What to do for invocation level artifacts for variant hash?
	hashes, err := s.logAnalysisClient.QueryArtifactPassingHashes(ctx, project, testID, artifactID)
	if err != nil {
		return nil, err
	}

	lines, err := s.fetchLines(ctx, art, hashes)
	if err != nil {
		return nil, err
	}

	aa := &pb.AnnotatedArtifact{
		Name:                         art.Name,
		ArtifactId:                   art.ArtifactId,
		ContentType:                  art.ContentType,
		SizeBytes:                    art.SizeBytes,
		ComparativeAnalysisSucceeded: len(hashes) > 0,
		Lines:                        lines,
	}
	return aa, nil
}

// populateFetchURLs populates FetchUrl and FetchUrlExpiration fields
// of the artifacts. Uses queriedRealms for GCS Artifacts ACL checking.
//
// Must be called from within some gRPC request handler.
func (s *resultDBServer) fetchLines(ctx context.Context, artifact *artifacts.ReadArtifact, hashes map[int64]struct{}) ([]*pb.AnnotatedLine, error) {
	// Start a reading stream.
	stream, err := s.ReadCASBlob(ctx, &bytestream.ReadRequest{
		ResourceName: artifactcontent.ResourceName(s.RBECASInstanceName, artifact.RBECASHash, artifact.SizeBytes),
		ReadLimit:    0,
	})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			// Do not lose the original error message.
			logging.Warningf(ctx, "RBE-CAS responded: %s", err)
			err = appstatus.Errorf(codes.NotFound, "artifact content no longer exists")
		}
		return nil, err
	}

	lines := []*pb.AnnotatedLine{}
	last_line := []byte{}

	for {
		_, readSpan := tracing.Start(ctx, "resultdb.readChunk")
		chunk, err := stream.Recv()
		if err == nil {
			readSpan.SetAttributes(attribute.Int("size", len(chunk.Data)))
		}
		tracing.End(readSpan, err)

		switch {
		case err == io.EOF:
			// We are done.
			// Process remainder of last chunk.
			return lines, nil

		case err != nil:
			if status.Code(err) == codes.NotFound {
				// Sometimes RBE-CAS doesn't report NotFound until the read
				// of the first chunk, so duplicate the NotFound handling
				// above.
				// Do not lose the original error message.
				logging.Warningf(ctx, "RBE-CAS responded: %s", err)
				err = appstatus.Errorf(codes.NotFound, "artifact content no longer exists")
			}
			return nil, err

		default:
			// Process the chunk.
			_, processSpan := tracing.Start(ctx, "resultdb.processChunk",
				attribute.Int("size", len(chunk.Data)),
			)
			var processed []*pb.AnnotatedLine
			processed, last_line, err = processChunk(chunk.Data, last_line, hashes)
			tracing.End(processSpan, err)
			if err != nil {
				logging.Warningf(ctx, "Failed to process a response chunk: %s", err)
				return nil, errors.Annotate(err, "processing a response chunk").Err()
			}
			lines = append(lines, processed...)
		}
	}
}

func processChunk(chunk []byte, last_line []byte, hashes map[int64]struct{}) ([]*pb.AnnotatedLine, []byte, error) {
	if len(chunk) == 0 {
		hash := loganalysis.HashLine(last_line)
		_, appears := hashes[hash]
		return []*pb.AnnotatedLine{
			{
				Content:         last_line,
				AppearsInPasses: appears,
			},
		}, nil, nil
	}
	ret := []*pb.AnnotatedLine{}
	lines := bytes.Split(chunk, []byte("\n"))
	for i, line := range lines[:len(lines)-1] {
		if i == 0 {
			line = append(last_line, lines[0]...)
		}
		hash := loganalysis.HashLine(line)
		_, appears := hashes[hash]
		ret = append(ret, &pb.AnnotatedLine{
			Content:         line,
			AppearsInPasses: appears,
		})
	}
	return ret, lines[len(lines)-1], nil
}
