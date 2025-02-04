// Copyright 2018 The LUCI Authors.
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

package sdlogger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"testing"

	"cloud.google.com/go/errorreporting"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/runtime/paniccatcher"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func use(ctx context.Context, out io.Writer, proto LogEntry) context.Context {
	return logging.SetFactory(ctx, Factory(&Sink{Out: out}, proto, nil))
}

func read(b *bytes.Buffer) *LogEntry {
	var result LogEntry
	if err := json.NewDecoder(b).Decode(&result); err != nil {
		panic(fmt.Sprintf("could not decode `%s`: %s", b.Bytes(), err))
	}
	return &result
}

func TestLogger(t *testing.T) {
	t.Parallel()

	c := context.Background()
	c, _ = testclock.UseTime(c, testclock.TestRecentTimeUTC)
	buf := bytes.NewBuffer([]byte{})

	ftt.Run("Basic", t, func(t *ftt.Test) {
		c = use(c, buf, LogEntry{TraceID: "hi"})
		logging.Infof(c, "test context")
		assert.That(t, read(buf), should.Match(&LogEntry{
			Message:   "test context",
			Severity:  InfoSeverity,
			Timestamp: Timestamp{Seconds: 1454472306, Nanos: 7},
			TraceID:   "hi", // copied from the prototype
		}))
	})

	ftt.Run("Simple fields", t, func(t *ftt.Test) {
		c = use(c, buf, LogEntry{})
		logging.NewFields(map[string]any{"foo": "bar"}).Infof(c, "test field")
		e := read(buf)
		assert.Loosely(t, e.Fields["foo"], should.Equal("bar"))
		assert.Loosely(t, e.Message, should.Equal(`test field :: {"foo":"bar"}`))
	})

	ftt.Run("Error field", t, func(t *ftt.Test) {
		c = use(c, buf, LogEntry{})
		c = logging.SetField(c, "foo", "bar")
		logging.WithError(fmt.Errorf("boom")).Infof(c, "boom")
		e := read(buf)
		assert.Loosely(t, e.Fields["foo"], should.Equal("bar"))             // still works
		assert.Loosely(t, e.Fields[logging.ErrorKey], should.Equal("boom")) // also works
		assert.Loosely(t, e.Message, should.Equal(`boom :: {"error":"boom", "foo":"bar"}`))
	})
}

type fakeCloudErrorsSink struct {
	CloudErrorsSink
	entry *errorreporting.Entry
}

func (f *fakeCloudErrorsSink) Write(lc *logging.LogContext, l *LogEntry) {
	if l.Severity == ErrorSeverity {
		errRptEntry := prepErrorReportingEntry(lc, l, nil)
		f.entry = &errRptEntry
	}
	f.Out.Write(lc, l)
}

func newFakeCloudErrorsSink(out io.Writer) *fakeCloudErrorsSink {
	return &fakeCloudErrorsSink{CloudErrorsSink: CloudErrorsSink{Out: &Sink{Out: out}}}
}

func useLog(ctx context.Context, fakeSink *fakeCloudErrorsSink, proto LogEntry) context.Context {
	return logging.SetFactory(ctx, Factory(fakeSink, proto, nil))
}

func TestErrorReporting(t *testing.T) {
	t.Parallel()

	ftt.Run("end to end", t, func(t *ftt.Test) {
		c := context.Background()
		c, _ = testclock.UseTime(c, testclock.TestRecentTimeUTC)
		buf := bytes.NewBuffer([]byte{})

		sink := newFakeCloudErrorsSink(buf)
		c = useLog(c, sink, LogEntry{TraceID: "trace123"})

		t.Run("logging panic stack", func(t *ftt.Test) {
			paniccatcher.Do(func() {
				panic("BOOM")
			}, func(p *paniccatcher.Panic) {
				p.Log(c, "Blew up")
			})

			// Split the message into a title part and the stack trace part.
			assert.That(t, sink.entry.Error.Error(), should.Equal("Blew up (Log Trace ID: trace123)"))
			assert.That(t, string(sink.entry.Stack), should.MatchRegexp(`^goroutine \d+ \[running\]\:.*`))

			// Passed the original error message to the sink unmodified.
			logOutput := read(buf)
			assert.That(t, logOutput.Message, should.MatchRegexp("^Blew up\ngoroutine \\d+ \\[running\\]\\:.*"))
		})

		t.Run("logging error with full stack", func(t *ftt.Test) {
			t.Skip("TODO: errors.Log doesn't capture Stack yet")

			errors.Log(c, errors.New("Blew up"))

			// Split the message into a title part and the stack trace part.
			assert.That(t, sink.entry.Error.Error(), should.Equal("Blew up (Log Trace ID: trace123)"))
			assert.That(t, string(sink.entry.Stack), should.MatchRegexp(`^goroutine \d+ \[running\]\:.*`))

			// Passed the original error message to the sink unmodified.
			logOutput := read(buf)
			assert.That(t, logOutput.Message, should.MatchRegexp("^Blew up\ngoroutine \\d+ \\[running\\]\\:.*"))
		})

		t.Run("logging error without stack", func(t *ftt.Test) {
			logging.Errorf(c, "test error")

			assert.That(t, sink.entry.Error.Error(), should.Equal("test error (Log Trace ID: trace123)"))
			assert.Loosely(t, sink.entry.Stack, should.NotBeNil)
			assert.That(t, read(buf), should.Match(&LogEntry{
				Message:   "test error",
				Severity:  ErrorSeverity,
				Timestamp: Timestamp{Seconds: 1454472306, Nanos: 7},
				TraceID:   "trace123",
			}))
		})

		t.Run("logging non-error", func(t *ftt.Test) {
			logging.Infof(c, "info")

			assert.Loosely(t, sink.entry, should.BeNil)
			assert.That(t, read(buf), should.Match(&LogEntry{
				Message:   "info",
				Severity:  InfoSeverity,
				Timestamp: Timestamp{Seconds: 1454472306, Nanos: 7},
				TraceID:   "trace123",
			}))
		})
	})
}

func TestCleanupStack(t *testing.T) {
	t.Parallel()

	call := func(s string) string {
		return string(cleanupStack([]byte(s)))
	}

	ftt.Run("Works", t, func(t *ftt.Test) {
		stack := `goroutine 19 [running]:
go.chromium.org/luci/common/logging/sdlogger.prepErrorReportingEntry(0xc0001abea0, 0x0)
	zzz/go.chromium.org/luci/common/logging/sdlogger/logger.go:210 +0x1d9
go.chromium.org/luci/common/logging/sdlogger.(*fakeCloudErrorsSink).Write(0xc0001913b0, 0xc0001abea0)
	zzz/infra/go/src/go.chromium.org/luci/common/logging/sdlogger/logger_test.go:91 +0x65
go.chromium.org/luci/common/logging/sdlogger.(*jsonLogger).LogCall(0xc0001da0c0, 0x3, 0x0?, {0x1683678, 0xa}, {0x0, 0x0, 0x0})
	zzz/infra/go/src/go.chromium.org/luci/common/logging/sdlogger/logger.go:311 +0x2f2
go.chromium.org/luci/common/logging.Errorf({0x176d680?, 0xc0001913e0?}, {0x1683678, 0xa}, {0x0, 0x0, 0x0})
	zzz/infra/go/src/go.chromium.org/luci/common/logging/exported.go:50 +0x71
go.chromium.org/luci/common/some/package.SomeCall.func2.2()
	zzz/infra/go/src/go.chromium.org/luci/common/some/package/file.go:150 +0x166
`

		expected := `goroutine 19 [running]:
go.chromium.org/luci/common/some/package.SomeCall.func2.2()
	zzz/infra/go/src/go.chromium.org/luci/common/some/package/file.go:150 +0x166
`

		assert.That(t, call(stack), should.Equal(expected))
	})

	ftt.Run("Skips unexpected stuff", t, func(t *ftt.Test) {
		assert.That(t, call(""), should.Equal(""))
		assert.That(t, call("abc"), should.Equal("abc"))
		assert.That(t, call("abc\ndef"), should.Equal("abc\ndef"))
	})
}

// A fuzz test to ensure cleanupStack doesn't panic.

func FuzzCleanupStack(f *testing.F) {
	stack := `goroutine 19 [running]:
go.chromium.org/luci/common/logging/sdlogger.prepErrorReportingEntry(0xc0001abea0, 0x0)
	zzz/go.chromium.org/luci/common/logging/sdlogger/logger.go:210 +0x1d9
go.chromium.org/luci/common/logging/sdlogger.(*fakeCloudErrorsSink).Write(0xc0001913b0, 0xc0001abea0)
	zzz/infra/go/src/go.chromium.org/luci/common/logging/sdlogger/logger_test.go:91 +0x65
go.chromium.org/luci/common/logging/sdlogger.(*jsonLogger).LogCall(0xc0001da0c0, 0x3, 0x0?, {0x1683678, 0xa}, {0x0, 0x0, 0x0})
	zzz/infra/go/src/go.chromium.org/luci/common/logging/sdlogger/logger.go:311 +0x2f2
go.chromium.org/luci/common/logging.Errorf({0x176d680?, 0xc0001913e0?}, {0x1683678, 0xa}, {0x0, 0x0, 0x0})
	zzz/infra/go/src/go.chromium.org/luci/common/logging/exported.go:50 +0x71
go.chromium.org/luci/common/some/package.SomeCall.func2.2()
	zzz/infra/go/src/go.chromium.org/luci/common/some/package/file.go:150 +0x166
`
	f.Add(stack)
	f.Fuzz(func(t *testing.T, s string) {
		out := string(cleanupStack([]byte(s)))
		switch {
		case len(out) > len(s):
			t.Errorf("output is larger than input:\n%q\n%q", s, out)
		case len(out) == len(s):
			if out != s {
				t.Errorf("unexpected mutation:\n%q\n%q", s, out)
			}
		}
	})
}
