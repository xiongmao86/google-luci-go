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
	"bytes"

	"github.com/vmihailenco/msgpack/v5"
)

func decodeVersion(b []byte, cb func(*msgpack.Decoder, uint64) error) error {
	dec := msgpack.GetDecoder()
	defer msgpack.PutDecoder(dec)

	dec.Reset(bytes.NewReader(b))

	version, err := dec.DecodeUint64()
	if err != nil {
		return err
	}

	return cb(dec, version)
}

func encode(version uint64, structp interface{}) []byte {
	enc := msgpack.GetEncoder()
	defer msgpack.PutEncoder(enc)

	buf := bytes.Buffer{}
	enc.Reset(&buf)
	enc.UseArrayEncodedStructs(true)
	enc.UseCompactInts(true)

	if err := enc.EncodeUint(version); err != nil {
		panic(err)
	}
	if err := enc.Encode(structp); err != nil {
		panic(err)
	}

	return buf.Bytes()
}
