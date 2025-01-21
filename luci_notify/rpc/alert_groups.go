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

// Package rpc contains the RPC handlers for the LUCI Notify service.
package rpc

import (
	"context"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"go.chromium.org/luci/grpc/appstatus"
	alertgroups "go.chromium.org/luci/luci_notify/internal/alert_groups"
	"go.chromium.org/luci/luci_notify/internal/sorbet"
	"go.chromium.org/luci/server/span"

	pb "go.chromium.org/luci/luci_notify/api/service/v1"
)

type alertGroupsServer struct {
	sc sorbet.GenerateClient
}

var _ pb.AlertGroupsServer = &alertGroupsServer{}

// NewAlertGroupsServer creates a new server to handle AlertGroups requests.
func NewAlertGroupsServer(sc sorbet.GenerateClient) *pb.DecoratedAlertGroups {
	return &pb.DecoratedAlertGroups{
		Prelude:  checkAllowedPrelude,
		Service:  &alertGroupsServer{sc: sc},
		Postlude: gRPCifyAndLogPostlude,
	}
}

// toAlertGroupProto converts an alert_groups.AlertGroup value to a pb.AlertGroup proto.
func toAlertGroupProto(value *alertgroups.AlertGroup) *pb.AlertGroup {
	return &pb.AlertGroup{
		Name:        value.Name,
		DisplayName: value.DisplayName,
		AlertNames:  value.AlertNames,
		CreateTime:  timestamppb.New(value.CreateTime),
		UpdateTime:  timestamppb.New(value.UpdateTime),
		Etag:        value.Etag(),
	}
}

// GetAlertGroup retrieves a specific alert group by name.
func (s *alertGroupsServer) GetAlertGroup(ctx context.Context, req *pb.GetAlertGroupRequest) (*pb.AlertGroup, error) {
	// TODO: What is the ACL model?
	alertGroup, err := alertgroups.Read(span.Single(ctx), req.Name)
	if err == alertgroups.ErrNotExists {
		return nil, appstatus.Errorf(codes.NotFound, "%s", err)
	} else if err != nil {
		return nil, err
	}
	return toAlertGroupProto(alertGroup), nil
}

// ListAlertGroups retrieves a list of alert groups, supporting pagination.
// Filtering is not yet implemented.
func (s *alertGroupsServer) ListAlertGroups(ctx context.Context, req *pb.ListAlertGroupsRequest) (*pb.ListAlertGroupsResponse, error) {
	// TODO: what is the ACL model?
	pageSize := int(req.PageSize)
	if pageSize == 0 {
		pageSize = 100 // Default page size
	}
	if pageSize < 0 || pageSize > 1000 {
		return nil, appstatus.Errorf(codes.InvalidArgument, "invalid page_size, must be between 1 and 1000")
	}
	alertGroups, nextPageToken, err := alertgroups.ListAlertGroups(span.Single(ctx), pageSize, req.PageToken, req.Filter)

	if err != nil {
		return nil, err
	}

	resp := &pb.ListAlertGroupsResponse{
		AlertGroups:   make([]*pb.AlertGroup, len(alertGroups)),
		NextPageToken: nextPageToken,
	}
	for i, ag := range alertGroups {
		resp.AlertGroups[i] = toAlertGroupProto(ag)
	}
	return resp, nil
}

// CreateAlertGroup creates a new alert group.
func (s *alertGroupsServer) CreateAlertGroup(ctx context.Context, req *pb.CreateAlertGroupRequest) (*pb.AlertGroup, error) {
	// TODO: ACL model?
	if err := checkAllowed(ctx, luciNotifyWriteAccessGroup); err != nil {
		return nil, err
	}
	ts, err := alertgroups.Create(span.Single(ctx), &alertgroups.AlertGroup{
		Name:        req.AlertGroup.Name,
		DisplayName: req.AlertGroup.DisplayName, // TODO: use AI automatically here?
		AlertNames:  req.AlertGroup.AlertNames,
	})
	if err != nil {
		return nil, err
	}
	return &pb.AlertGroup{
		Name:        req.AlertGroup.Name,
		DisplayName: req.AlertGroup.DisplayName,
		AlertNames:  req.AlertGroup.AlertNames,
		CreateTime:  timestamppb.New(ts),
		UpdateTime:  timestamppb.New(ts),
		Etag:        (&alertgroups.AlertGroup{DisplayName: req.AlertGroup.DisplayName, AlertNames: req.AlertGroup.AlertNames}).Etag(),
	}, nil
}

// UpdateAlertGroup updates an existing alert group.
func (s *alertGroupsServer) UpdateAlertGroup(ctx context.Context, req *pb.UpdateAlertGroupRequest) (*pb.AlertGroup, error) {
	// TODO: ACL Model?
	if err := checkAllowed(ctx, luciNotifyWriteAccessGroup); err != nil {
		return nil, err
	}

	ag, err := alertgroups.Read(span.Single(ctx), req.AlertGroup.Name)
	if err != nil {
		return nil, err
	}
	if req.AlertGroup.Etag != "" && req.AlertGroup.Etag != ag.Etag() {
		return nil, appstatus.Errorf(codes.Aborted, "etag mismatch")
	}

	mask := req.UpdateMask
	if mask == nil {
		mask = &fieldmaskpb.FieldMask{Paths: []string{"display_name", "alert_names"}}
	}

	paths := mask.GetPaths()
	if slices.Contains(paths, "display_name") {
		ag.DisplayName = req.AlertGroup.DisplayName
	}
	if slices.Contains(paths, "alert_names") {
		ag.AlertNames = req.AlertGroup.AlertNames
	}

	ts, err := alertgroups.Update(span.Single(ctx), ag)
	if err != nil {
		return nil, err
	}

	return &pb.AlertGroup{
		Name:        ag.Name,
		DisplayName: ag.DisplayName,
		AlertNames:  ag.AlertNames,
		CreateTime:  timestamppb.New(ag.CreateTime),
		UpdateTime:  timestamppb.New(ts),
		Etag:        ag.Etag(),
	}, nil
}

// DeleteAlertGroup deletes an existing alert group.
func (s *alertGroupsServer) DeleteAlertGroup(ctx context.Context, req *pb.DeleteAlertGroupRequest) (*emptypb.Empty, error) {
	// TODO: ACL Model?
	if err := checkAllowed(ctx, luciNotifyWriteAccessGroup); err != nil {
		return nil, err
	}

	err := alertgroups.Delete(span.Single(ctx), req.Name)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// AnalyzeAlertGroup analyzes an alert group and returns suggested title and summary.
func (s *alertGroupsServer) AnalyzeAlertGroup(ctx context.Context, req *pb.AnalyzeAlertGroupRequest) (*pb.AnalyzeAlertGroupResponse, error) {

	// alertGroup, err := alertgroups.Read(span.Single(ctx), req.Name)

	// if err != nil {
	// 	return nil, err
	// }

	// analyzeAlertsReq := &pb.AnalyzeAlertsRequest{
	// 	Alerts: make([]*pb.AnalyzeAlertEntry, len(alertGroup.AlertNames)),
	// }

	// for i, name := range alertGroup.AlertNames {
	// 	analyzeAlertsReq.Alerts[i] = &pb.AnalyzeAlertEntry{Name: name}

	// }

	// analyzeAlertsResp, err := s.AnalyzeAlerts(ctx, analyzeAlertsReq)

	// if err != nil {
	// 	return nil, err
	// }

	return &pb.AnalyzeAlertGroupResponse{

		// Title:      analyzeAlertsResp.Title,
		// Summary:    analyzeAlertsResp.Summary,
		Confidence: 0.8, // Placeholder value

	}, nil

}

// SuggestAlertGroupTitle suggests a title for an alert group based on its name or alerts.
func (s *alertGroupsServer) SuggestAlertGroupTitle(ctx context.Context, req *pb.SuggestAlertGroupTitleRequest) (*pb.SuggestAlertGroupTitleResponse, error) {
	// For now just use AnalyzeAlertGroup title.
	analyzeReq := &pb.AnalyzeAlertGroupRequest{
		Name: req.AlertGroupName,
	}
	analyzeResponse, err := s.AnalyzeAlertGroup(ctx, analyzeReq)
	if err != nil {
		return nil, err
	}
	return &pb.SuggestAlertGroupTitleResponse{
		SuggestedTitle: analyzeResponse.Title,
		Confidence:     0.8, // Placeholder value
	}, nil
}
