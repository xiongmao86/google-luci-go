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
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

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

var (
	FatalReplicaUpdateError = errors.New("fatal error when updating replica")
	TransientReplicaUpdateError = errors.New("transient error when updating replica")
)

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

	switch err := datastore.Get(ctx, replicaState); {
	case err == nil:
		return replicaState, nil
	case errors.Is(err, datastore.ErrNoSuchEntity):
		return nil, nil
	default:
		return nil, errors.Annotate(err, "failed getting AuthReplicaState").Err()
	}
}

func pushToReplica(ctx context.Context, replicaURL string, authDBBlob []byte, keyName string, sig []byte) error {
	replicaURL = strings.TrimRight(replicaURL, "/")
	var protocol string
	if info.IsDevAppServer(ctx) {
		protocol = "http://"
	} else {
		protocol = "https://"
	}
	if !strings.HasPrefix(replicaURL, protocol) {
		return errors.Annotate(FatalReplicaUpdateError,
			"incorrect protocol - must use '%s' but replica URL is '%s'",
			protocol, replicaURL).Err()
	}

	pushURL := replicaURL + "/auth/api/v1/internal/replication"
	requestTarget, err := url.Parse(pushURL)
	if err != nil {
		return errors.Annotate(FatalReplicaUpdateError,
			"error parsing replica push URL '%s': %s",
			pushURL, err).Err()
	}

	// Pass signature via the headers.
	headers := http.Header{
		"Content-Type": []string{"application/octet-stream"},
		"X-URLFetch-Service-Id": []string{getURLFetchServiceID(ctx)},
		"X-AuthDB-SigKey-v1": []string{keyName},
		"X-AuthDB-SigVal-v1": []string{string(sig)},
	}
	// On dev appserver emulate X-Appengine-Inbound-Appid header.
	if info.IsDevAppServer(ctx) {
		headers.Add("X-Appengine-Inbound-Appid", info.AppID(ctx))
	}

	c, cancel := clock.WithTimeout(ctx, 70*time.Second)
	defer cancel()
	client := &http.Client{
		Transport: urlfetch.Get(c),
		// Don't follow redirects.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(&http.Request{
		Method: "POST",
		URL: requestTarget,
		Header: headers,
		Body: io.NopCloser(bytes.NewReader(authDBBlob)),
		ContentLength: int64(len(authDBBlob)),
	})

}

// updateReplicaStateOnSuccess updates an AuthReplicaState after a
// successful direct push of the AuthDB.
//
// MUST be called in a datastore transaction.
func updateReplicaStateOnSuccess(ctx context.Context, replicaKey *datastore.Key,
	started, finished time.Time, currentRevision *protocol.AuthDBRevision, authCodeVersion string) (int64, error) {
	if datastore.CurrentTransaction(ctx) == nil {
		panic("updateReplicaStateOnSuccess must be called in a transaction")
	}

	// Get currently stored replica state. May be ahead of the state
	// initially fetched when processing replication tasks. If missing,
	// the replica was removed from the replication list (and shouldn't be
	// added back).
	replica, err := getAuthReplicaState(ctx, replicaKey)
	if err != nil {
		return 0, err
	}
	if replica == nil {
		logging.Infof(ctx, "skipping state update - replica was removed")
		return 0, nil
	}

	if replica.AuthDBRev >= currentRevision.AuthDbRev {
		// The replica state has already been updated by another task;
		// don't mess with it.
		return replica.AuthDBRev, nil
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
		return replica.AuthDBRev, errors.Annotate(err, "error updating stored AuthReplicaState").Err()
	}

	return replica.AuthDBRev, nil
}

// updateReplicaStateOnFail updates an AuthReplicaState after a failed
// attempt to push the AuthDB to a replica.
//
// MUST be called in a datastore transaction.
func updateReplicaStateOnFail(ctx context.Context, replicaKey *datastore.Key, started, finished time.Time, oldAuthDBRev int64, pushErr error) (int64, error) {
	if datastore.CurrentTransaction(ctx) == nil {
		panic("updateReplicaStateOnFail must be called in a transaction")
	}

	// Get currently stored replica state.
	replica, err := getAuthReplicaState(ctx, replicaKey)
	if err != nil {
		return 0, err
	}
	if replica == nil {
		logging.Infof(ctx, "skipping state update - replica was removed")
		return 0, nil
	}

	if replica.AuthDBRev > oldAuthDBRev {
		// The replica state has already been updated by another task;
		// don't mess with it.
		return replica.AuthDBRev, nil
	}

	// Update the push attempt fields and add the error message to the
	// last known state.
	replica.PushStartedTS = started
	replica.PushFinishedTS = finished
	if errors.Is(pushErr, FatalReplicaUpdateError) {
		replica.PushStatus = ReplicaPushStatusFatalError
	} else {
		replica.PushStatus = ReplicaPushStatusTransientError
	}
	replica.PushError = pushErr.Error()

	if err := datastore.Put(ctx, replica); err != nil {
		return replica.AuthDBRev, errors.Annotate(err, "error updating stored AuthReplicaState").Err()
	}

	return replica.AuthDBRev, nil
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
