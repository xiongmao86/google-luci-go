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

package paginator

import (
	"encoding/base64"
	"encoding/json"
	"hash/fnv"
	"sort"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/grpc/appstatus"
)

type Paginator struct {
	DefaultPageSize int32
	MaxPageSize     int32
}

type token struct {
	Hash   string
	Offset int64
}

func (p Paginator) Offset(request proto.Message) (int64, error) {
	// Make a copy of the request as we are going to mutate it.
	msg := request.ProtoReflect()
	field := msg.Descriptor().Fields().ByName("page_token")
	if field == nil {
		return 0, errors.New("request message does not have a page_token field")
	}
	tokenString := msg.Get(field).String()
	if tokenString == "" {
		return 0, nil
	}
	tokenBytes, err := base64.URLEncoding.DecodeString(tokenString)
	if err != nil {
		return 0, InvalidTokenError(err)
	}
	t := &token{}
	if err := json.Unmarshal(tokenBytes, &t); err != nil {
		return 0, InvalidTokenError(err)
	}
	if t.Hash != hashMessage(msg) {
		return 0, InvalidTokenError(errors.New("request message fields do not match page token"))
	}
	return t.Offset, nil
}

func (p Paginator) Token(request proto.Message, offset int64) (string, error) {
	t := &token{
		Hash:   hashMessage(request.ProtoReflect()),
		Offset: offset,
	}
	bytes, err := json.Marshal(t)
	if err != nil {
		return "", errors.Annotate(err, "creating next_page_token").Err()
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

func (p Paginator) Limit(requestedPageSize int32) int32 {
	if requestedPageSize <= 0 {
		requestedPageSize = p.DefaultPageSize
	}
	if requestedPageSize > p.MaxPageSize {
		requestedPageSize = p.MaxPageSize
	}
	return requestedPageSize
}

func hashMessage(msg protoreflect.Message) string {
	keys := []string{}
	values := map[string]string{}
	msg.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		name := fd.Name()
		if name == "page_token" || name == "page_size" {
			return true
		}
		keys = append(keys, string(name))
		values[string(name)] = v.String()
		return true
	})
	hash := fnv.New64a()
	sortedKeys := sort.StringSlice(keys)
	for _, key := range sortedKeys {
		hash.Write([]byte(key))
		hash.Write([]byte(values[key]))
	}
	return strconv.FormatUint(hash.Sum64(), 36)
}

// InvalidToken annotates the error with InvalidArgument appstatus.
func InvalidTokenError(err error) error {
	return appstatus.Attachf(err, codes.InvalidArgument, "invalid page_token")
}
