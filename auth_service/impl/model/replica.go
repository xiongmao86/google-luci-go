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

// Package model contains model definitions for Auth Service.
//
// This file contains functionality related to the "direct push" method
// of AuthDB replication.
package model

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/gae/service/info"
	"go.chromium.org/luci/gae/service/urlfetch"
	"go.chromium.org/luci/server/auth/service/protocol"
)

// The possible values for the PushStatus field of AuthReplicaState.
const (
	ReplicaPushStatusSuccess ReplicaPushStatus = iota
	ReplicaPushStatusTransientError
	ReplicaPushStatusFatalError
)

// ReplicaUpdateError wraps an error that occurred when attempting to
// directly push a new AuthDB revision to a replica.
type ReplicaUpdateError struct {
	RootErr error
	IsFatal bool
}

func (r *ReplicaUpdateError) Error() string {
	var desc string
	if r.IsFatal {
		desc = "fatal"
	} else {
		desc = "non-fatal"
	}
	return fmt.Sprintf("(%s) %s", desc, r.RootErr)
}

func (r *ReplicaUpdateError) Unwrap() error {
	return r.RootErr
}

// ReplicaPushStatus is an enum for the replica push attempt status.
type ReplicaPushStatus int

// AuthReplicaState is the last known state of a Replica as known by
// Auth Service.
type AuthReplicaState struct {
	Kind string `gae:"$kind,AuthReplicaState"`
	// ID is GAE Application ID of the Replica.
	ID string `gae:"$id,self"`
	// Parent is replicasRootKey().
	Parent *datastore.Key `gae:"$parent"`

	// URL of a host to push updates to.
	ReplicaURL string `gae:"replica_url,noindex"`
	//Revision of auth DB replica is synced to.
	AuthDBRev int64 `gae:"auth_db_rev,noindex"`
	// Time when AuthDBRev was created (by primary clock).
	RevModifiedTS time.Time `gae:"rev_modified_ts,noindex"`
	// Value of components.auth.version.__version__ used by replica.
	AuthCodeVersion string `gae:"auth_code_version,noindex"`

	// Timestamp of when last push attempt started.
	PushStartedTS time.Time `gae:"push_started_ts,noindex"`
	// Timestamp of when last push attempt finished (successfully or not).
	PushFinishedTS time.Time `gae:"push_finished_ts,noindex"`
	// Status of last push attempt. See ReplicaPushStatus* enumeration.
	PushStatus ReplicaPushStatus `gae:"push_status,noindex"`
	// Error message of last push attempt, or empty string if it was successful.
	PushError string `gae:"push_error,noindex"`
}

// replicasRootKey is th eroot key for AuthReplicaState entities. The
// entity itself doesn't exist.
func replicasRootKey(ctx context.Context) *datastore.Key {
	// This is intentionally not under model.go's RootKey(). It has
	// nothing to do with the AuthDB itself.
	return datastore.NewKey(ctx, "AuthReplicaStateRoot", "root", 0, nil)
}

// replicaStateKey returns the corresponding key for the given app's
// AuthReplicaState entity.
func replicaStateKey(ctx context.Context, appID string) *datastore.Key {
	return datastore.NewKey(ctx, "AuthReplicaState", appID, 0, replicasRootKey(ctx))
}

// getAllStaleReplicas gets all the AuthReplicaState entities that are
// behind the given authDBRev.
func getAllStaleReplicas(ctx context.Context, authDBRev int64) ([]*AuthReplicaState, error) {
	query := datastore.NewQuery("AuthReplicaState").Ancestor(replicasRootKey(ctx))
	var replicaStates []*AuthReplicaState
	err := datastore.GetAll(ctx, query, &replicaStates)
	if err != nil {
		return nil, errors.Annotate(err, "error getting all AuthReplicaState entities").Err()
	}

	staleReplicas := []*AuthReplicaState{}
	for _, replica := range replicaStates {
		if replica.AuthDBRev < authDBRev {
			staleReplicas = append(staleReplicas, replica)
		}
	}

	return staleReplicas, nil
}

func getAuthReplicaState(ctx context.Context, key *datastore.Key) (*AuthReplicaState, error) {
	replicaState := &AuthReplicaState{}
	if populated := datastore.PopulateKey(replicaState, key); !populated {
		return nil, errors.New("failed getting AuthReplicaState; problem setting key")
	}

	if err := datastore.Get(ctx, replicaState); err != nil {
		return nil, errors.Annotate(err, "failed getting AuthReplicaState").Err()
	}

	return replicaState, nil
}

func pushToReplica(ctx context.Context, replicaURL string, authDBBlob []byte,
	encodedSig, keyName string) (*protocol.ReplicationPushResponse, *ReplicaUpdateError) {
	replicaURL = strings.TrimRight(replicaURL, "/")
	var schema string
	if info.IsDevAppServer(ctx) {
		schema = "http://"
	} else {
		schema = "https://"
	}
	if !strings.HasPrefix(replicaURL, schema) {
		return nil, &ReplicaUpdateError{
			RootErr: fmt.Errorf("incorrect protocol - must use '%s' but replica URL is '%s'", schema, replicaURL),
			IsFatal: true,
		}
	}

	pushURL := replicaURL + "/auth/api/v1/internal/replication"
	requestTarget, err := url.Parse(pushURL)
	if err != nil {
		return nil, &ReplicaUpdateError{
			RootErr: fmt.Errorf("error parsing replica push URL '%s': %s", pushURL, err),
			IsFatal: true,
		}
	}

	// Pass signature via the headers.
	headers := http.Header{
		"Content-Type":          []string{"application/octet-stream"},
		"X-URLFetch-Service-Id": []string{getURLFetchServiceID(ctx)},
		"X-AuthDB-SigKey-v1":    []string{keyName},
		"X-AuthDB-SigVal-v1":    []string{encodedSig},
	}
	// On dev appserver emulate X-Appengine-Inbound-Appid header.
	if info.IsDevAppServer(ctx) {
		headers.Add("X-Appengine-Inbound-Appid", info.AppID(ctx))
	}

	// This deadline corresponds to:
	// - 60 sec for GAE foreground request; plus
	// - 10 sec to account for URL Fetch lag.
	c, cancel := clock.WithTimeout(ctx, 70*time.Second)
	defer cancel()
	client := &http.Client{
		Transport: urlfetch.Get(c),
		// Don't follow redirects (required for 'X-Appengine-Inbound-Appid'
		// to work).
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(&http.Request{
		Method:        "POST",
		URL:           requestTarget,
		Header:        headers,
		Body:          io.NopCloser(bytes.NewReader(authDBBlob)),
		ContentLength: int64(len(authDBBlob)),
	})
	if err != nil {
		return nil, &ReplicaUpdateError{
			RootErr: err,
			IsFatal: true,
		}
	}
	defer res.Body.Close()

	// Any transport-level error is transient.
	if res.StatusCode != 200 {
		return nil, &ReplicaUpdateError{
			RootErr: fmt.Errorf("push request failed with HTTP code %d", res.StatusCode),
			IsFatal: false,
		}
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, &ReplicaUpdateError{
			RootErr: errors.Annotate(err, "failed to read response body").Err(),
			IsFatal: true,
		}
	}

	// Deserialize the response.
	pushResponse := &protocol.ReplicationPushResponse{}
	if err := proto.Unmarshal(body, pushResponse); err != nil {
		return nil, &ReplicaUpdateError{
			RootErr: errors.Annotate(err, "failed to unmarshal response").Err(),
			IsFatal: true,
		}
	}

	switch pushResponse.Status {
	case protocol.ReplicationPushResponse_APPLIED:
		// Do nothing; the update was successful.
	case protocol.ReplicationPushResponse_SKIPPED:
		// Do nothing; the replica had this (or a later) version already.
	case protocol.ReplicationPushResponse_FATAL_ERROR:
		return nil, &ReplicaUpdateError{
			RootErr: fmt.Errorf("replica returned fatal error (error code %d)",
				pushResponse.ErrorCode),
			IsFatal: true,
		}
	case protocol.ReplicationPushResponse_TRANSIENT_ERROR:
		return nil, &ReplicaUpdateError{
			RootErr: fmt.Errorf("replica returned transient error (error code %d)",
				pushResponse.ErrorCode),
			IsFatal: false,
		}
	default:
		return nil, &ReplicaUpdateError{
			RootErr: fmt.Errorf("unexpected response status: %d (error code %d)",
				pushResponse.Status, pushResponse.ErrorCode),
			IsFatal: true,
		}
	}

	// The replica either applied or skipped the update; CurrentRevision
	// should be included in the response.
	if pushResponse.CurrentRevision == nil {
		return nil, &ReplicaUpdateError{
			RootErr: fmt.Errorf("incomplete response; missing CurrentRevision"),
			IsFatal: true,
		}
	}

	return pushResponse, nil
}

// updateReplicaState updates an AuthReplicaState after an attempted
// direct push of the AuthDB.
//
// Returns whether the push attempt should be retried.
func updateReplicaState(ctx context.Context, replicaID string,
	authDBRev, oldReplicaRev int64, started, finished time.Time,
	pushResponse *protocol.ReplicationPushResponse, pushErr *ReplicaUpdateError) bool {
	if pushErr != nil {
		logging.Errorf(ctx, "error when pushing update to replica %s: %s")

		storedReplicaRev, err := updateReplicaStateOnFail(ctx, replicaID,
			oldReplicaRev, started, finished, pushErr.Error(), pushErr.IsFatal)
		if err != nil {
			if errors.Is(err, datastore.ErrNoSuchEntity) {
				// Do not retry; the replica was removed.
				return false
			}

			logging.Errorf(ctx,
				"error when updating AuthReplicaState on failure for replica %s: %s",
				replicaID, err)
			return true
		}

		if pushErr.IsFatal || storedReplicaRev > authDBRev {
			// Do not retry; the push error was fatal, or the replica has been
			// updated successfully with a later revision of the AuthDB.
			return false
		}

		return true
	}

	storedReplicaRev, err := updateReplicaStateOnSuccess(ctx, replicaID,
		started, finished, pushResponse.CurrentRevision,
		pushResponse.AuthCodeVersion)
	if err != nil {
		if errors.Is(err, datastore.ErrNoSuchEntity) {
			// Do not retry; the replica was removed.
			return false
		}

		logging.Errorf(ctx,
			"error when updating AuthReplicaState for replica %s on success: %s",
			replicaID, err)
		// The direct push update should be retried as the replica state
		// may not be accurate.
		return true
	}

	logging.Infof(ctx, "replica %s has been updated to AuthDB Rev %d",
		replicaID, storedReplicaRev)
	return false
}

// updateReplicaStateOnSuccess updates an AuthReplicaState after a
// successful direct push of the AuthDB.
//
// Returns the replica's AuthDB revision as stored in Datastore after
// any updates.
func updateReplicaStateOnSuccess(ctx context.Context, replicaID string,
	started, finished time.Time, currentRevision *protocol.AuthDBRevision,
	authCodeVersion string) (int64, error) {
	var storedReplicaRev int64
	err := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		// Get currently stored replica state. May be ahead of the state
		// initially fetched when processing replication tasks. If missing,
		// the replica was removed from the replication list (and shouldn't
		// be added back).
		replica, err := getAuthReplicaState(ctx, replicaStateKey(ctx, replicaID))
		if err != nil {
			return err
		}

		storedReplicaRev = replica.AuthDBRev
		if storedReplicaRev >= currentRevision.AuthDbRev {
			// The replica state has already been updated by another task;
			// don't mess with it.
			return nil
		}

		// Update the AuthReplicaState.
		replica.AuthDBRev = currentRevision.AuthDbRev
		replica.RevModifiedTS = time.UnixMicro(currentRevision.ModifiedTs)
		replica.AuthCodeVersion = authCodeVersion
		replica.PushStartedTS = started
		replica.PushFinishedTS = finished
		replica.PushStatus = ReplicaPushStatusSuccess
		replica.PushError = ""

		if err := datastore.Put(ctx, replica); err != nil {
			return err
		}
		storedReplicaRev = replica.AuthDBRev

		return nil
	}, nil)
	return storedReplicaRev, err
}

// updateReplicaStateOnFail updates an AuthReplicaState after a failed
// attempt to push the AuthDB to a replica.
//
// Returns the replica's AuthDB revision as stored in Datastore after
// any updates.
func updateReplicaStateOnFail(ctx context.Context, replicaID string,
	oldReplicaRev int64, started, finished time.Time, errMsg string,
	isFatal bool) (int64, error) {
	var storedReplicaRev int64
	err := datastore.RunInTransaction(ctx, func(ctx context.Context) error {
		// Get currently stored replica state.
		replica, err := getAuthReplicaState(ctx, replicaStateKey(ctx, replicaID))
		if err != nil {
			return err
		}

		storedReplicaRev = replica.AuthDBRev
		if storedReplicaRev > oldReplicaRev {
			// The replica state has already been updated by another task;
			// don't mess with it.
			return nil
		}

		// Update the push attempt fields to the last known state.
		replica.PushStartedTS = started
		replica.PushFinishedTS = finished
		replica.PushError = errMsg
		if isFatal {
			replica.PushStatus = ReplicaPushStatusFatalError
		} else {
			replica.PushStatus = ReplicaPushStatusTransientError
		}

		if err := datastore.Put(ctx, replica); err != nil {
			return err
		}

		return nil
	}, nil)
	return storedReplicaRev, err
}

// getURLFetchServiceID returns a value for X-URLFetch-Service-Id header
// for GAE <-> GAE calls.
//
// Usually it can be omitted. It is required in certain environments.
func getURLFetchServiceID(ctx context.Context) string {
	if info.IsDevAppServer(ctx) {
		return "LOCAL"
	}

	hostnameParts := strings.Split(info.DefaultVersionHostname(ctx), ".")
	if len(hostnameParts) >= 3 {
		return strings.ToUpper(hostnameParts[len(hostnameParts)-2])
	}

	return "APPSPOT"
}
