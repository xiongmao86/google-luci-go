// Copyright 2025 The LUCI Authors.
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

package logging

import (
	"context"
)

// SetStack returns a new context with the given stack set in it.
//
// All messages logged through it will be associated with this stack trace.
// This must be a stack trace in a format compatible with what is produced by
// https://pkg.go.dev/runtime/debug#Stack.
//
// It is used only by logger implementation that supports stack traces, which
// are currently only server-side logger logging to Cloud Error Reporting.
func SetStack(ctx context.Context, stack string) context.Context {
	return modifyCtx(ctx, func(lc *LogContext) { lc.Stack = stack })
}
