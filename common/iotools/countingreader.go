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

package iotools

import (
	"io"
)

// CountingReader is an io.Reader which also supports accessing the number of
// bytes currently written.
//
// Implementations of this interface may also implement io.ByteReader.
type CountingReader interface {
	io.Reader

	// Retrieve the number of bytes which have been written to this
	// CountingReader.
	GetCount() int64

	// Resets the current byte count.
	ResetCount()
}

// NewCountingReader constructs a CountingReader from r.
//
// If `r` implements io.ByteReader, this will return a concrete type which also
// directly implements those and passes through to the underlying Reader's
// method.
//
// Note that implementations returned by this function are not thread-safe, even
// if `r` itself is thread-safe. We considered adding atomics to protect the
// counter, but the performance implications were unclear, and it still raised
// questions around the safety of caller which expect to be able to call
// GetCount or ResetCount in conjunction with Read across threads.
func NewCountingReader(r io.Reader) CountingReader {
	switch x := r.(type) {
	case interface {
		io.Reader
		io.ByteReader
	}:
		return &countingByteReader{r: x}
	}
	return &countingReader{r: r}
}

type countingReader struct {
	counter
	r io.Reader // The underlying io.Reader.
}

var _ CountingReader = (*countingReader)(nil)
var _ io.Reader = (*countingReader)(nil)

// Read implements io.Reader.
func (r *countingReader) Read(buf []byte) (int, error) {
	amount, err := r.r.Read(buf)
	r.add(amount)
	return amount, err
}

type countingByteReader struct {
	counter
	r interface {
		io.Reader
		io.ByteReader
	}
}

var _ CountingReader = (*countingByteReader)(nil)
var _ io.ByteReader = (*countingByteReader)(nil)
var _ io.Reader = (*countingByteReader)(nil)

// Read implements io.Reader.
func (r *countingByteReader) Read(buf []byte) (int, error) {
	amount, err := r.r.Read(buf)
	r.add(amount)
	return amount, err
}

// ReadByte implements io.ByteReader
func (r *countingByteReader) ReadByte() (byte, error) {
	byt, err := r.r.ReadByte()
	r.add(1)
	return byt, err
}
