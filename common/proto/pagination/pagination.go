// Copyright 2021 The LUCI Authors.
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

// Package pagination securily handles page sizes and tokens in list-like RPCs.
//
// This package expects incoming requests and outgoing reponses types to be
// protobuf messages in compliance with AIP-158 (https://google.aip.dev/158).
//
// While it's up to the application to compute semantic page tokens, this
// package automatically encryption of the page token before handing it off
// to the user as `next_page_token`. When processing incoming request with
// non-empty `page_token`, automatically decrypts it. This provides the
// following guarantees:
//
//   1. Application-produced page token, which may contain sensitive
//      information, won't be leaked to the user.
//
//      This is useful if your List-like RPC is iterating over a mixed
//      collection of items, some of which the user is't allowed to read,
//      but to which the "next_page_token" cursor may need to be pointing to
//      (e.g. Datastore cursors). See discussion on
//      https://chromium-review.googlesource.com/c/3150713/2 for illustration.
//
//   2. User-provided "page_token" in requests are integrity-checked, meaning
//      the application can trust that the page token was produced by this
//      application. That said, the context in which the page token was produced
//      may not necessarily be tied to the user.
package pagination

import (
	"context"
	"encoding/base64"
	"fmt"
	"reflect"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
	"go.chromium.org/luci/server/secrets"
)

// Request is proto message for the List method compliant with AIP-158.
//
// See https://google.aip.dev/158.
type Request interface {
	GetPageSize() int32
	GetPageToken() string
	proto.Message
}

// Response is proto message for the List method compliant with AIP-158.
//
// See https://google.aip.dev/158.
//
// NOTE: because proto.Messages don't yet have setters,
// this package modifies the "NextPageToken" field using reflection.
type Response interface {
	GetNextPageToken() string
	proto.Message
}

// EncryptString encrypts and sets the next page token in response given the
// plaintext string page token.
//
// The kind argument must be same as used in DecodeString. It's used for
// integrity checking. Changing it will invalidate all previously created page
// tokens.
func EncryptString(ctx context.Context, kind string, resp Response, pageToken string) error {
	return encrypt(ctx, kind, resp, []byte(pageToken))
}

// DecryptString returns plaintext string page token and page size of the
// incoming request.
//
// Validates the request, returning appstatus-based errors, which are safe to be returned
// to the user as is (see https://go.chromium.org/luci/grpc/appstatus for more
// details).
//
// The kind argument must be same as used in DecryptString. It's used for
// integrity checking. Changing it will invalidate all previously created page
// tokens.
//
// The defaultPageSize and maxPageSize args automatically cap the page size.
func DecryptString(ctx context.Context, kind string, req Request, defaultPageSize, maxPageSize int32) (string, int32, error) {
	switch rawToken, size, err := decrypt(ctx, kind, req, defaultPageSize, maxPageSize); {
	case err != nil:
		return "", 0, err
	case len(rawToken) == 0:
		return "", size, nil
	default:
		return string(rawToken), size, nil
	}
}

// InvalidPageToken annotates the error with InvalidArgument appstatus.
//
// The passed error's message isn't exposed to the calling user.
// Use this for additional validation or decoding page tokens to ensure
// consistent use-facing messages.
func InvalidPageToken(err error) error {
	return appstatus.Attachf(err, codes.InvalidArgument, "invalid page_token")
}

func encrypt(ctx context.Context, kind string, resp Response, pageToken []byte) error {
	f := reflect.ValueOf(resp).Elem().FieldByName("NextPageToken")
	if !f.CanSet() {
		return errors.Reason("pagination.encode can't set NextPageToken field in the response %T", resp).Err()
	}

	bytes, err := secrets.Encrypt(ctx, pageToken, cryptoAdditionalData(kind))
	if err != nil {
		return err
	}
	// Use RawURLEncoding for safe embedding in URLs.
	f.SetString(base64.RawURLEncoding.EncodeToString(bytes))
	return nil
}

func decrypt(ctx context.Context, kind string, req Request, defaultPageSize, maxPageSize int32) ([]byte, int32, error) {
	if defaultPageSize > maxPageSize {
		panic(fmt.Errorf("pagination.decode: invalid use: default page size (%d) is larger than max value (%d)", defaultPageSize, maxPageSize))
	}
	size, err := capPageSize(req, defaultPageSize, maxPageSize)
	if err != nil {
		return nil, 0, err
	}

	if req.GetPageToken() == "" {
		return nil, size, nil
	}

	ciphertext, err := base64.RawURLEncoding.DecodeString(req.GetPageToken())
	if err != nil {
		return nil, 0, InvalidPageToken(err)
	}

	switch bytes, err := secrets.Decrypt(ctx, ciphertext, cryptoAdditionalData(kind)); {
	case err != nil:
		return nil, 0, InvalidPageToken(err)
	default:
		return bytes, size, nil
	}
}

// additionalDataPrefix is shared prefix for additionalData used for verifying
// integrity of the page tokens.
//
// Changing this will invalidate all outstanding page tokens.
const additionalDataPrefix = "common/proto/pagination:"

func cryptoAdditionalData(kind string) []byte {
	out := make([]byte, 0, len(additionalDataPrefix)+len(kind))
	out = append(out, additionalDataPrefix...)
	out = append(out, kind...)
	return out
}

// capPageSize validates and caps the page size.
func capPageSize(req Request, defaultValue, maxValue int32) (int32, error) {
	switch v := req.GetPageSize(); {
	case v < 0:
		return 0, appstatus.Errorf(codes.InvalidArgument, "invalid page_size %d, must be >= 0", v)
	case v == 0:
		return defaultValue, nil
	case v < maxValue:
		return v, nil
	default:
		return maxValue, nil
	}
}
