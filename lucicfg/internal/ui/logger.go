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

package ui

import (
	"context"

	"go.chromium.org/luci/common/logging"
)

// activityLogger is a logging.Logger that forwards messages to the activity.
type activityLogger struct {
	activity *Activity
	callCtx  context.Context     // a context of a particular logging call
	lc       *logging.LogContext // a logging context at the logging call
}

func (l *activityLogger) Debugf(fmt string, args ...any) {
	l.LogCall(logging.Debug, 1, fmt, args)
}

func (l *activityLogger) Infof(fmt string, args ...any) {
	l.LogCall(logging.Info, 1, fmt, args)
}

func (l *activityLogger) Warningf(fmt string, args ...any) {
	l.LogCall(logging.Warning, 1, fmt, args)
}

func (l *activityLogger) Errorf(fmt string, args ...any) {
	l.LogCall(logging.Error, 1, fmt, args)
}

func (l *activityLogger) LogCall(level logging.Level, calldepth int, f string, args []any) {
	l.activity.logCall(l.callCtx, l.lc, level, calldepth+1, f, args)
}
