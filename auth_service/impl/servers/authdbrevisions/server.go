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

// Package authdbrevisions contains methods to work with authdbrevisions.
package authdbrevisions

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	"go.chromium.org/luci/auth_service/api/rpcpb"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/grpc/grpcutil"
	"go.chromium.org/luci/server/router"
)

// Server implements AuthDB server.
type Server struct {
	rpcpb.UnimplementedAuthDBRevisionsServer
}

// GetSnapshot implements the corresponding RPC method.
func (*Server) GetSnapshot(ctx context.Context, request *rpcpb.GetSnapshotRequest) (*rpcpb.Snapshot, error) {
	if request.Revision < 0 {
		return nil, status.Errorf(codes.InvalidArgument, "Negative revision numbers are not valid")
	}
	switch snapshot, err := model.GetAuthDBSnapshot(ctx, int(request.Revision)); {
	case err == nil:
		snapshotProto := snapshot.ToProto()
		if request.SkipBody {
			snapshotProto.AuthDbDeflated = nil
		}
		return snapshotProto, nil
	case err == datastore.ErrNoSuchEntity:
		return nil, status.Errorf(codes.NotFound, "AuthDB revision %v not found", request.Revision)
	default:
		return nil, errors.Annotate(err, "unknown err").Err()
	}
}

// GetSnapshotLatest implements the corresponding RPC method.
func (s *Server) GetSnapshotLatest(ctx context.Context, request *rpcpb.GetSnapshotLatestRequest) (*rpcpb.Snapshot, error) {
	switch latest, err := model.GetAuthDBSnapshotLatest(ctx); {
	case err == nil:
		return s.GetSnapshot(ctx, &rpcpb.GetSnapshotRequest{
			Revision: int64(latest.AuthDBRev),
			SkipBody: request.SkipBody,
		})
	case err == datastore.ErrNoSuchEntity:
		return nil, status.Errorf(codes.NotFound, "AuthDBSnapshotLatest not found")
	default:
		return nil, errors.Annotate(err, "unknown error while trying to get AuthDBSnapshotLatest").Err()
	}
}

func (s *Server) handleLegacyAuthDBServing(ctx *router.Context) error {
	c, r, w := ctx.Context, ctx.Request, ctx.Writer
	logging.Infof(c, "%v", r)

	_, skipBody := r.URL.Query()["skip_body"]

	latest := ctx.Params.ByName("REVID") == "latest"
	var jsonSnapshot []byte
	var err error
	m := protojson.MarshalOptions{
		UseProtoNames: true,
	}
	if !latest {
		revID, err := strconv.ParseInt(ctx.Params.ByName("REVID"), 10, 32)
		if err != nil {
			return status.Errorf(codes.InvalidArgument, "not a number")
		}
		snapshot, _ := s.GetSnapshot(c, &rpcpb.GetSnapshotRequest{
			Revision: revID,
			SkipBody: skipBody,
		})
		jsonSnapshot, _ = m.Marshal(snapshot)
	} else {
		jsonSnapshot, err = s.getAuthDBSnapshotLatestLegacy(c, skipBody)
	}
	if err != nil {
		return err
	}
	// jsonSnapshot = []byte(fmt.Sprintf(`"{snapshot":%s}`, jsonSnapshot))
	w.Write(jsonSnapshot)

	return nil
}

func (s *Server) getAuthDBSnapshotLegacy(ctx context.Context, rid int, skipBody bool) ([]byte, error) {
	var jsonSnapshot []byte
	snapshot, err := model.GetAuthDBSnapshot(ctx, rid)
	snapshotProto, err := s.GetSnapshot(ctx, &rpcpb.GetSnapshotRequest{Revision: int64(rid), SkipBody: skipBody})

	switch err {
	case nil:
		if skipBody {
			snapshot.AuthDBDeflated = []byte("")
		}
		jsonSnapshot, err = json.Marshal(map[string]interface{}{
			"snapshot": snapshotProto,
		})
		if err != nil {
			return nil, errors.Annotate(err, "issue converting snapshot to json").Err()
		}
		return jsonSnapshot, nil
	case datastore.ErrNoSuchEntity:
		return nil, status.Errorf(codes.NotFound, "authdb rev %v not found", rid)
	default:
		return nil, status.Errorf(codes.Unknown, "error unknown")
	}
}

func (s *Server) getAuthDBSnapshotLatestLegacy(ctx context.Context, skipBody bool) ([]byte, error) {
	if latest, err := model.GetAuthDBSnapshotLatest(ctx); err != nil {
		return nil, errors.Annotate(err, "issue getting AuthDBSnapshotLatest entity").Err()
	} else {
		return s.getAuthDBSnapshotLegacy(ctx, latest.AuthDBRev, skipBody)
	}
}

// Install non-pRPC HTTP handlers onto this router.
func (s *Server) InstallHandlers(r *router.Router, mw router.MiddlewareChain) {
	r.GET("/auth_service/api/v1/authdb/revisions/:REVID", mw, adaptGrpcErr(s.handleLegacyAuthDBServing))
}

// adaptGrpcErr knows how to convert gRPC-style errors to ugly looking HTTP
// error pages with appropriate HTTP status codes.
//
// Recognizes either real gRPC errors (produced with status.Errorf) or
// grpc-tagged errors produced via grpcutil.
func adaptGrpcErr(h func(*router.Context) error) router.Handler {
	return func(ctx *router.Context) {
		err := grpcutil.GRPCifyAndLogErr(ctx.Context, h(ctx))
		if code := grpc.Code(err); code != codes.OK {
			http.Error(ctx.Writer, grpc.ErrorDesc(err), grpcutil.CodeStatus(code))
		}
	}
}
