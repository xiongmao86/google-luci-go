// Copyright 2023 The LUCI Authors.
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

package clients

import (
	"context"

	"cloud.google.com/go/storage"
	"github.com/googleapis/google-cloud-go-testing/storage/stiface"
	"go.chromium.org/luci/common/errors"
)

var gsClientCtxKey = "holds the Google Cloud Storage client"

// GsClient is an interface for interacting with Cloud Storage.
type GsClient interface {
	stiface.Client
	// SignedURL is used to generate a signed url for a given GCS object.
	SignedURL(bucket, object string, opts *storage.SignedURLOptions) (string, error)
}

type prodClient struct {
	stiface.Client
	plainClient *storage.Client
}

// SignedURL is used to generate a signed url for a given GCS object.
func (p prodClient) SignedURL(bucket, object string, opts *storage.SignedURLOptions) (string, error) {
	// Use https://pkg.go.dev/cloud.google.com/go/storage#BucketHandle.SignedURL
	// to generate the signed URL.
	url, err := p.plainClient.Bucket(bucket).SignedURL(object, opts)
	if err != nil {
		return "", errors.Reason("SignedURL(%q/%q): %v", bucket, object, err).Err()
	}
	return url, nil
}

// NewProdClient create a prodClient.
func NewProdClient(ctx context.Context) (GsClient, error) {
	client, err := storage.NewClient(ctx)
	if err != nil {
		return nil, err
	}
	sClient := stiface.AdaptClient(client)
	return &prodClient{
		sClient, client,
	}, nil
}

// WithGsClient returns a new context with the given GsClient.
func WithGsClient(ctx context.Context, client GsClient) context.Context {
	return context.WithValue(ctx, &gsClientCtxKey, client)
}

// GetGsClient returns the GsClient installed in the current context.
func GetGsClient(ctx context.Context) GsClient {
	return ctx.Value(&gsClientCtxKey).(GsClient)
}
