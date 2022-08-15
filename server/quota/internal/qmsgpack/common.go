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

package qmsgpack

import (
	"strings"

	"github.com/shamaton/msgpack/v2"
	"go.chromium.org/luci/common/errors"
)

func decodeVersion(b []byte, cb func([]byte, uint64) error) error {
	var version uint64
	if err := msgpack.Unmarshal(b[:1], &version); err != nil {
		return err
	}
	return cb(b[1:], version)
}

func encode(version uint64, structp interface{}) []byte {
	buf, err := msgpack.Marshal(&version)
	if err != nil {
		panic(err)
	}

	buf2, err := msgpack.MarshalAsArray(structp)
	if err != nil {
		panic(err)
	}

	return append(buf, buf2...)
}

func decodeMpk(buf []byte, val interface{}) (err error) {
	// unfortunately, shamaton/msgpack tends to panic on truncated messages :(
	defer func() {
		if rec := recover(); rec != nil {
			var ok bool
			if err, ok = rec.(error); !ok {
				panic(rec) // no idea what this thing is
			}
			if strings.HasPrefix(err.Error(), "runtime error: index out of range") {
				err = errors.Annotate(err, "truncated msgpack data").Err()
			} else {
				// for now let's let everything else panic because we don't want to hide
				// some other bug.
				panic(rec)
			}
		}
	}()
	return msgpack.UnmarshalAsArray(buf, val)
}
