// Copyright 2015 The LUCI Authors.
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

// CountingWriter is an io.Writer which also supports accessing the number of
// bytes currently written.
//
// Implementations of this interface may also implement io.ByteWriter or
// io.StringWriter.
type CountingWriter interface {
	io.Writer

	// Retrieve the number of bytes which have been written to this
	// CountingWriter.
	GetCount() int64

	// Resets the current byte count.
	ResetCount()
}

// NewCountingWriter constructs a CountingWriter from w.
//
// If `w` implements io.ByteWriter and/or io.StringWriter, this will return
// a concrete type which also directly implements those and passes through to
// the underlying Writer's method.
//
// Note that implementations returned by this function are not thread-safe, even
// if `w` itself is thread-safe. We considered adding atomics to protect the
// counter, but the performance implications were unclear, and it still raised
// questions around the safety of caller which expect to be able to call
// GetCount or ResetCount in conjunction with Write across threads.
func NewCountingWriter(w io.Writer) CountingWriter {
	switch x := w.(type) {
	case interface {
		io.Writer
		io.ByteWriter
		io.StringWriter
	}:
		return &countingByteStringWriter{w: x}
	case interface {
		io.Writer
		io.StringWriter
	}:
		return &countingStringWriter{w: x}
	case interface {
		io.Writer
		io.ByteWriter
	}:
		return &countingByteWriter{w: x}
	}
	return &countingWriter{w: w}
}

type counter struct {
	_count int64
}

func (w *counter) GetCount() int64 {
	return w._count
}

func (w *counter) ResetCount() {
	w._count = 0
}

func (w *counter) add(amount int) {
	w._count += int64(amount)
}

type countingWriter struct {
	counter
	w io.Writer // The underlying io.Writer.
}

var _ CountingWriter = (*countingWriter)(nil)
var _ io.Writer = (*countingWriter)(nil)

// Write implements io.Writer.
func (w *countingWriter) Write(buf []byte) (int, error) {
	amount, err := w.w.Write(buf)
	w.add(amount)
	return amount, err
}

type countingByteWriter struct {
	counter
	w interface {
		io.Writer
		io.ByteWriter
	}
}

var _ CountingWriter = (*countingByteWriter)(nil)
var _ io.ByteWriter = (*countingByteWriter)(nil)
var _ io.Writer = (*countingByteWriter)(nil)

// Write implements io.Writer.
func (w *countingByteWriter) Write(buf []byte) (int, error) {
	amount, err := w.w.Write(buf)
	w.add(amount)
	return amount, err
}

// WriteByte implements io.ByteWriter
func (w *countingByteWriter) WriteByte(c byte) error {
	err := w.w.WriteByte(c)
	w.add(1)
	return err
}

type countingStringWriter struct {
	counter
	w interface {
		io.Writer
		io.StringWriter
	}
}

var _ CountingWriter = (*countingStringWriter)(nil)
var _ io.StringWriter = (*countingStringWriter)(nil)
var _ io.Writer = (*countingStringWriter)(nil)

// Write implements io.Writer.
func (w *countingStringWriter) Write(buf []byte) (int, error) {
	amount, err := w.w.Write(buf)
	w.add(amount)
	return amount, err
}

// WriteString implements io.StringWriter
func (w *countingStringWriter) WriteString(s string) (int, error) {
	amount, err := w.w.WriteString(s)
	w.add(amount)
	return amount, err
}

type countingByteStringWriter struct {
	counter
	w interface {
		io.Writer
		io.ByteWriter
		io.StringWriter
	}
}

var _ CountingWriter = (*countingByteStringWriter)(nil)
var _ io.StringWriter = (*countingByteStringWriter)(nil)
var _ io.ByteWriter = (*countingByteStringWriter)(nil)
var _ io.Writer = (*countingByteStringWriter)(nil)

// Write implements io.Writer.
func (w *countingByteStringWriter) Write(buf []byte) (int, error) {
	amount, err := w.w.Write(buf)
	w.add(amount)
	return amount, err
}

// WriteString implements io.StringWriter
func (w *countingByteStringWriter) WriteString(s string) (int, error) {
	amount, err := w.w.WriteString(s)
	w.add(amount)
	return amount, err
}

// WriteByte implements io.ByteWriter
func (w *countingByteStringWriter) WriteByte(c byte) error {
	err := w.w.WriteByte(c)
	w.add(1)
	return err
}
