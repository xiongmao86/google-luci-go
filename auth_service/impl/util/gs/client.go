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
	"fmt"
	"net/http"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/option"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/gcloud/gs"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/auth"
)

const (
	// The chunk size to use when uploading to GS.
	MaxChunkSize = 262144 * 34 // ~= 9 MB
)

// Client abstracts functionality to connect with and use Google
// Storage from the actual Google Storage client.
//
// Non-production implementations are used primarily for testing.
type Client interface {
	// Close closes the connection to Google Storage.
	Close() error

	// WriteFile writes the given data to the GS path with the object ACLs
	// provided.
	WriteFile(ctx context.Context, path gs.Path, contentType string, data []byte, acls []storage.ACLRule) error
}

type gsClient struct {
	baseClient *storage.Client
}

func NewGSClient(ctx context.Context) (*gsClient, error) {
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
		baseClient: client,
	}, nil
}

func (c *gsClient) Close() error {
	if c.baseClient != nil {
		return c.baseClient.Close()
	}
	return nil
}

func (c *gsClient) WriteFile(ctx context.Context, path gs.Path, contentType string, data []byte, acls []storage.ACLRule) error {
	if c.baseClient == nil {
		return fmt.Errorf("aborting - Google Storage client was not initialized")
	}

	bucket, name := gs.Path(path).Split()

	writer := c.baseClient.Bucket(bucket).Object(name).NewWriter(ctx)
	writer.ContentType = contentType
	writer.ACL = acls
	writer.ChunkSize = MaxChunkSize
	writer.ChunkRetryDeadline = 30 * time.Second

	if _, err := writer.Write(data); err != nil {
		writer.Close()
		return errors.Annotate(err, "error uploading %s", path).Err()
	}

	if err := writer.Close(); err != nil {
		return errors.Annotate(err, "error uploading %s", path).Err()
	}

	logging.Debugf(ctx, "write was successful for %s: %+v", name, writer.Attrs())
	return nil
}
