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
	"time"

	"cloud.google.com/go/storage"
	"golang.org/x/exp/slices"

	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/gcloud/gs"
	"go.chromium.org/luci/gae/service/datastore"

	"go.chromium.org/luci/server/auth/service/protocol"
)

// mockedGSClientKey is the context key to indicate using a mocked GS
// client in tests.
var mockedGSClientKey = "mock Google Storage client"

type AuthDBReader struct {
	// Account that should be able to read AuthDB Google Storage dump.
	//
	// These are accounts that have explicitly requested access to the
	// AuthDB via API call to
	// `/auth_service/api/v1/authdb/subscription/authorization`.
	//
	// They all belong to `auth-trusted-services` group.
	// Note that we can't just authorize all members of
	// `auth-trusted-services` since in general we can't enumerate them
	// (for example, there's no way to enumerate glob entries like
	// *@example.com).
	Kind   string         `gae:"$kind,AuthDBReader"`
	Parent *datastore.Key `gae:"$parent"`

	// The account email.
	ID string `gae:"$id"`

	//AuthorizedTS is the time this account was last authorized.
	AuthorizedTS time.Time `gae:"authorized_at,noindex"`
}

func authDBReadersRootKey(ctx context.Context) *datastore.Key {
	return datastore.NewKey(ctx, "AuthDBReadersRoot", "root", 0, nil)
}

func authDBReaderKey(ctx context.Context, email string) (*datastore.Key, error) {
	if len(email) >= 200 {
		return nil, fmt.Errorf("email is too long: %s", email)
	}
	return datastore.NewKey(ctx, "AuthDBReader", email, 0, authDBReadersRootKey(ctx)), nil
}

func getAuthorizedEmails(ctx context.Context) ([]string, error) {
	// Query for all AuthDBReader entities' keys.
	q := datastore.NewQuery("AuthDBReader").Ancestor(authDBReadersRootKey(ctx)).KeysOnly(true)
	var readerKeys []*datastore.Key
	err := datastore.GetAll(ctx, q, &readerKeys)
	if err != nil {
		return []string{}, errors.Annotate(err, "error getting all AuthDBReader entities").Err()
	}

	// Get the emails from the ID field.
	emails := make([]string, len(readerKeys))
	for i, key := range readerKeys {
		emails[i] = key.StringID()
	}

	// Return the sorted emails.
	slices.Sort(emails)
	return emails, nil
}

func constructReadACLs(readers []string) []storage.ACLRule {
	acls := make([]storage.ACLRule, len(readers))
	for i, reader := range readers {
		acls[i] = storage.ACLRule{
			Entity: storage.ACLEntity(fmt.Sprintf("user-%s", reader)),
			Role:   storage.RoleReader,
		}
	}
	return acls
}

func UploadAuthDB(ctx context.Context, signedAuthDB *protocol.SignedAuthDB, revision *protocol.AuthDBRevision, dryRun bool) error {
	gsPath := "qwerty/uiop" // get path from config
	gsPath = strings.TrimRight(gsPath, "/")
	if gsPath == "" {
		return nil
	}

	var fileBaseName string
	if dryRun {
		fileBaseName = "V2latest"
	} else {
		fileBaseName = "latest"
	}

	readers, err := getAuthorizedEmails(ctx)
	if err != nil {
		return errors.Annotate(err, "error getting authorized reader emails").Err()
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
