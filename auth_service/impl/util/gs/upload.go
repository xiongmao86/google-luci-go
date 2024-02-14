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

package gs

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/gcloud/gs"
	"go.chromium.org/luci/server/auth/service/protocol"

	"go.chromium.org/luci/auth_service/internal/configs/srvcfg/settingscfg"
)

// mockedGSClientKey is the context key to indicate using a mocked GS
// client in tests.
var mockedGSClientKey = "mock Google Storage client"

func constructReadACLs(readers stringset.Set) []storage.ACLRule {
	acls := make([]storage.ACLRule, len(readers))
	i := 0
	for reader := range readers {
		acls[i] = storage.ACLRule{
			Entity: storage.ACLEntity(fmt.Sprintf("user-%s", reader)),
			Role:   storage.RoleReader,
		}
		i++
	}
	return acls
}

// IsUploadEnabled returns whether Google Storage uploads are enabled.
func IsUploadEnabled(ctx context.Context) bool {
	gsPath, err := GetPath(ctx)
	if err != nil {
		return false
	}
	return gsPath != ""
}

// GetPath returns the sanitized Google Storage path from
// settings.cfg.
func GetPath(ctx context.Context) (string, error) {
	cfg, err := settingscfg.Get(ctx)
	if err != nil {
		return "", errors.Annotate(err, "error getting settings.cfg").Err()
	}
	path := cfg.GetAuthDbGsPath()
	return strings.TrimRight(path, "/"), nil
}

// UploadAuthDB uploads the signed AuthDB and AuthDBRevision to Google
// Storage.
func UploadAuthDB(ctx context.Context, signedAuthDB *protocol.SignedAuthDB, revision *protocol.AuthDBRevision, readers stringset.Set, dryRun bool) error {
	gsPath, err := GetPath(ctx)
	if err != nil || gsPath == "" {
		return nil
	}

	fileBaseName := "latest"
	if dryRun {
		fileBaseName = "V2latest"
	}

	acls := constructReadACLs(readers)

	client, err := newClient(ctx)
	if err != nil {
		return err
	}
	defer client.Close()

	// Upload signed AuthDB.
	authDBData, err := proto.Marshal(signedAuthDB)
	if err != nil {
		return fmt.Errorf("error marshalling signed AuthDB")
	}
	authDBPath := gs.Path(fmt.Sprintf("%s/%s.db", gsPath, fileBaseName))
	err = client.WriteFile(ctx, authDBPath, "application/protobuf", authDBData, acls)
	if err != nil {
		return errors.Annotate(err, "failed to upload %s", authDBPath).Err()
	}

	// Upload AuthDBRevision.
	authDBRevision, err := json.Marshal(revision)
	if err != nil {
		return fmt.Errorf("error marshalling AuthDBRevision")
	}
	revPath := gs.Path(fmt.Sprintf("%s/%s.json", gsPath, fileBaseName))
	err = client.WriteFile(ctx, revPath, "application/json", authDBRevision, acls)
	if err != nil {
		return errors.Annotate(err, "failed to upload %s", revPath).Err()
	}

	return nil
}

// UpdateReaders updates which users have read access to the latest
// signed AuthDB and AuthDBRevision in Google Storage.
func UpdateReaders(ctx context.Context, readers stringset.Set, dryRun bool) error {
	gsPath, err := GetPath(ctx)
	if err != nil || gsPath == "" {
		return nil
	}

	fileBaseName := "latest"
	if dryRun {
		fileBaseName = "V2latest"
	}

	client, err := newClient(ctx)
	if err != nil {
		return err
	}
	defer client.Close()

	exts := []string{"db", "json"}
	errs := errors.MultiError{}
	for _, ext := range exts {
		path := gs.Path(fmt.Sprintf("%s/%s.%s", gsPath, fileBaseName, ext))
		errs.MaybeAdd(client.UpdateReadACL(ctx, path, readers))
	}

	return errs.AsError()
}

func newClient(ctx context.Context) (Client, error) {
	if mockClient, ok := ctx.Value(&mockedGSClientKey).(*MockClient); ok {
		// return a mock of the Google storage client for tests.
		return mockClient, nil
	}

	client, err := NewGSClient(ctx)
	if err != nil {
		return nil, errors.Annotate(err, "errorr making Google Storage client").Err()
	}

	return client, nil
}
