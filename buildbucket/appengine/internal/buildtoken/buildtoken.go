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

// Package buildtoken provide related functions for dealing with build tokens.
package buildtoken

import (
	"context"
	"encoding/base64"

	"github.com/google/tink/go/subtle/random"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/secrets"

	pb "go.chromium.org/luci/buildbucket/proto"
)

const (
	// Sanity length limitation for build tokens to allow us to quickly reject
	// potentially abusive inputs.
	buildTokenMaxLength = 200
)

// additionalData gives additional context to an encrypted secret, to prevent
// the cyphertext from being used in contexts other than this buildtoken
// package.
var additionalData = []byte("buildtoken")

// GenerateToken generates base64 encoded byte string token for a build.
// In the future, it will be replaced by a self-verifiable token.
func GenerateToken(_ context.Context, buildID int64, purpose pb.TokenBody_Purpose) (string, error) {
	return generatePlaintextToken(buildID, purpose)
}

func generateEncryptedToken(ctx context.Context, buildID int64, purpose pb.TokenBody_Purpose) (string, error) {
	tkBody := &pb.TokenBody{
		BuildId: buildID,
		Purpose: purpose,
		State:   random.GetRandomBytes(16),
	}

	tkBytes, err := proto.Marshal(tkBody)
	if err != nil {
		return "", err
	}
	encBytes, err := secrets.Encrypt(ctx, tkBytes, additionalData)
	if err != nil {
		return "", err
	}
	tkEnvelop := &pb.TokenEnvelope{
		Version: pb.TokenEnvelope_ENCRYPTED,
		Payload: encBytes,
	}
	tkeBytes, err := proto.Marshal(tkEnvelop)
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(tkeBytes)
	return token, nil
}

func generatePlaintextToken(buildID int64, purpose pb.TokenBody_Purpose) (string, error) {
	tkBody := &pb.TokenBody{
		BuildId: buildID,
		Purpose: purpose,
		State:   random.GetRandomBytes(16),
	}

	tkBytes, err := proto.Marshal(tkBody)
	if err != nil {
		return "", err
	}
	tkEnvelop := &pb.TokenEnvelope{
		Version: pb.TokenEnvelope_UNENCRYPTED_PASSWORD_LIKE,
		Payload: tkBytes,
	}
	tkeBytes, err := proto.Marshal(tkEnvelop)
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(tkeBytes)
	return token, nil
}

// ParseToTokenBody deserializes the build token and returns the token body.
func ParseToTokenBody(ctx context.Context, bldTok string) (tb *pb.TokenBody, authenticated bool, err error) {
	if len(bldTok) > buildTokenMaxLength {
		err = errors.Reason("build token is too long: %d > %d", len(bldTok), buildTokenMaxLength).Err()
		return
	}
	tokBytes, err := base64.RawURLEncoding.DecodeString(bldTok)
	if err != nil {
		err = errors.Annotate(err, "error decoding token").Err()
		return
	}

	msg := &pb.TokenEnvelope{}
	if err = proto.Unmarshal(tokBytes, msg); err != nil {
		err = errors.Annotate(err, "error unmarshalling token").Err()
		return
	}

	tb = &pb.TokenBody{}
	var payload []byte

	switch msg.Version {
	case pb.TokenEnvelope_UNENCRYPTED_PASSWORD_LIKE:
		logging.Infof(ctx, "buildtoken: unencrypted")
		payload = msg.Payload

	case pb.TokenEnvelope_ENCRYPTED:
		logging.Infof(ctx, "buildtoken: encrypted")
		if payload, err = secrets.Decrypt(ctx, msg.Payload, additionalData); err != nil {
			err = errors.Annotate(err, "error decrypting token").Err()
			return
		}
		authenticated = true

	default:
		err = errors.Reason("token with version %d is not supported", msg.Version).Err()
		return
	}

	err = errors.Annotate(
		proto.Unmarshal(payload, tb),
		"error unmarshalling token payload").Err()
	return
}
