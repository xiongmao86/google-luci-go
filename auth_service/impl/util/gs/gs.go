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

// Package gcs contains functionality related to Google Cloud Storage
// of AuthDB.
package gs

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/gcloud/gs"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/service/protocol"
)

func UploadAuthDB(ctx context.Context, signedAuthDB *protocol.SignedAuthDB, revision *protocol.AuthDBRevision, dryRun bool) error {
	gsPath := ""// get path from config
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

	readers := []string{}//get readers

	// Upload signed AuthDB.
	authDBData, err := proto.Marshal(signedAuthDB)
	if err != nil {
		return fmt.Errorf("error marshalling signed AuthDB")
	}
	err = uploadFile(ctx, fmt.Sprintf("%s/%s.db", gsPath, fileBaseName), authDBData, "application/protobuf", readers)
	if err != nil {
		return errors.Annotate(err, "failed to upload v2latest.db").Err()
	}

	return nil
}

type gsClient struct {
	context context.Context
	baseClient *storage.Client
}

func newClient(ctx context.Context) (*gsClient, error) {
	logging.Debugf(ctx, "Creating new Google Storage client")
	tr, err := auth.GetRPCTransport(ctx, auth.AsSelf, auth.WithScopes(auth.CloudOAuthScopes...))
	if err != nil {
		return nil, errors.Annotate(err, "failed to get the authenticating transport").Err()
	}

	var opts []option.ClientOption
	if tr != nil {
		opts = []option.ClientOption{
			option.WithHTTPClient(&http.Client{Transport: tr}),
		}
	}

	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, errors.Annotate(err, "failed to create Google Storage client").Err()
	}

	return &gsClient{
		context: ctx,
		baseClient: client,
	}, nil
}

func (c *gsClient) close() error {
	if c.baseClient != nil {
		return c.baseClient.Close()
	}
	return nil
}

func (c *gsClient) writeFile(path string, data []byte, contentType string, acls []storage.ACLRule) error {
	if c.baseClient == nil {
		return fmt.Errorf("aborting - Google Storage client was not initialized")
	}

	bucket, name := gs.Path(path).Split()
	writer := c.baseClient.Bucket(bucket).Object(name).NewWriter(c.context)
	writer.ContentType = contentType
	writer.ACL = acls

	if _, err := writer.Write(data); err != nil {
		writer.Close()
		return errors.Annotate(err, "error while writing").Err()
	}

	if err := writer.Close(); err != nil {
		return errors.Annotate(err, "error closing writer").Err()
	}

	logging.Infof(c.context, "write was successful for %s: %+v", writer.Attrs())
	return nil
}

func constructReadACL(readers []string) []storage.ACLRule {
	acl := make([]storage.ACLRule, len(readers))
	for i, reader := range readers {
		acl[i] = storage.ACLRule{
			Entity: storage.ACLEntity(fmt.Sprintf("user-%s", reader)),
			Role: storage.RoleReader,
		}
	}
	return acl
}

func uploadFile(ctx context.Context, path string, data []byte, contentType string, readers []string) error {
	client, err := newClient(ctx)
	if err != nil {
		return err
	}
	defer client.close()

	if err := client.writeFile(path, data, contentType, constructReadACL(readers)); err != nil {
		return errors.Annotate(err, "failed to write %s", path).Err()
	}

	return nil
}
