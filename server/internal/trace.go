// Copyright 2019 The LUCI Authors.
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

package internal

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"sync/atomic"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	oteltrace "go.opentelemetry.io/otel/trace"

	"go.chromium.org/luci/common/trace"
)

// EnableOpenTelemetryTracing installs OpenTelemetry as a tracing backend for
// LUCI packages.
//
// TODO(vadimsh): Get rid of it and use OpenTelemetry API directly.
func EnableOpenTelemetryTracing() TracingConfigurator {
	b := &otelBackend{}
	trace.SetBackend(b)
	return b
}

// TracingConfigurator allows to configure a backend installed previously.
type TracingConfigurator interface {
	// Configure configures the tracing backend. Must be called before first use.
	Configure(tracer oteltrace.Tracer, propagator propagation.TextMapPropagator)
}

type tracingCfg struct {
	tracer     oteltrace.Tracer
	propagator propagation.TextMapPropagator
}

type otelBackend struct {
	cfg atomic.Value
}

func (b *otelBackend) Configure(tracer oteltrace.Tracer, propagator propagation.TextMapPropagator) {
	b.cfg.Store(tracingCfg{tracer, propagator})
}

func (b *otelBackend) StartSpan(ctx context.Context, name string, kind trace.SpanKind) (context.Context, trace.Span) {
	cfg := b.cfg.Load()
	if cfg == nil {
		return ctx, trace.NullSpan{}
	}
	otelKind := oteltrace.SpanKindUnspecified
	switch kind {
	case trace.SpanKindInternal:
		otelKind = oteltrace.SpanKindInternal
	case trace.SpanKindClient:
		otelKind = oteltrace.SpanKindClient
	}
	ctx, span := cfg.(tracingCfg).tracer.Start(ctx, name, oteltrace.WithSpanKind(otelKind))
	if span.IsRecording() {
		return ctx, otelSpan{span}
	}
	return ctx, trace.NullSpan{}
}

func (b *otelBackend) PropagateSpanContext(ctx context.Context, span trace.Span, req *http.Request) *http.Request {
	cfg := b.cfg.Load()
	if cfg == nil {
		return req
	}

	// Inject the new context into the request, this also makes a shallow copy.
	req = req.WithContext(ctx)

	// We are about to set some headers, clone the headers map. No need to do
	// a deep clone, since we aren't going to add values to existing slices.
	header := make(http.Header, len(req.Header))
	for k, v := range req.Header {
		header[k] = v
	}
	req.Header = header

	// Inject tracing headers.
	cfg.(tracingCfg).propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	return req
}

func (b *otelBackend) SpanContext(ctx context.Context) string {
	if sc := oteltrace.SpanContextFromContext(ctx); sc.IsValid() {
		blob := sc.SpanID()
		return fmt.Sprintf("%s/%d;o=%d",
			sc.TraceID().String(),
			binary.BigEndian.Uint64(blob[:]),
			int64(sc.TraceFlags()),
		)
	}
	return ""
}

////////////////////////////////////////////////////////////////////////////////

type otelSpan struct {
	span oteltrace.Span
}

// End marks the span as finished (with the given status).
func (s otelSpan) End(err error) {
	if err != nil {
		s.span.RecordError(err)
		s.span.SetStatus(codes.Error, err.Error())
	}
	s.span.End()
}

// Attribute annotates the span with an attribute.
func (s otelSpan) Attribute(key string, val any) {
	switch val := val.(type) {
	case string:
		s.span.SetAttributes(attribute.String(key, val))
	case bool:
		s.span.SetAttributes(attribute.Bool(key, val))
	case int:
		s.span.SetAttributes(attribute.Int64(key, int64(val)))
	case int64:
		s.span.SetAttributes(attribute.Int64(key, val))
	default:
		s.span.SetAttributes(attribute.String(key, fmt.Sprintf("%#v", val)))
	}
}
