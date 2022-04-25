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

package teelogger

import (
	"context"

	"go.chromium.org/luci/common/logging"
)

// isLogging specifies if message is expected to be logged.
type isLogging func(logging.Logger, logging.Level) bool

type teeImpl struct {
	f isLogging
	l []logging.Logger
}

func (t *teeImpl) Debugf(fmt string, args ...interface{}) {
	t.LogCall(logging.Debug, 1, fmt, args)
}

func (t *teeImpl) Infof(fmt string, args ...interface{}) {
	t.LogCall(logging.Info, 1, fmt, args)
}

func (t *teeImpl) Warningf(fmt string, args ...interface{}) {
	t.LogCall(logging.Warning, 1, fmt, args)
}

func (t *teeImpl) Errorf(fmt string, args ...interface{}) {
	t.LogCall(logging.Error, 1, fmt, args)
}

func (t *teeImpl) LogCall(level logging.Level, calldepth int, f string, args []interface{}) {
	for _, l := range t.l {
		if t.f == nil || t.f(l, level) {
			l.LogCall(level, calldepth+1, f, args)
		}
	}
}

// Use adds a tee logger to the context, using the logger factory in
// the context, as well as the other loggers produced by given factories.
//
// We use factories (instead of logging.Logger instances), since we must be able
// to produce logging.Logger instances bound to contexts to be able to use
// logging levels are fields (they are part of the context state).
func Use(ctx context.Context, factories ...logging.Factory) context.Context {
	if cur := logging.GetFactory(ctx); cur != nil {
		factories = append([]logging.Factory{cur}, factories...)
	}
	return logging.SetFactory(ctx, func(ic context.Context) logging.Logger {
		loggers := make([]logging.Logger, len(factories))
		for i, f := range factories {
			loggers[i] = f(ic)
		}
		f := func(_ logging.Logger, level logging.Level) bool {
			return logging.IsLogging(ic, level)
		}
		return &teeImpl{f, loggers}
	})
}

// Filtered is a static representation of a single entry to filter messages to
// loggres by provided level.
type Filtered struct {
	Factory logging.Factory
	Level   logging.Level
}

// UseFiltered adds a tee logger to the context, using the logger factory in
// the context, as well as the other loggers produced by given filtereds.
//
// The logger instance bound to context is used with level provided by context.
func UseFiltered(ctx context.Context, filtereds ...Filtered) context.Context {
	cur := logging.GetFactory(ctx)
	count := len(filtereds)
	if cur != nil {
		count += 1
	}
	return logging.SetFactory(ctx, func(ic context.Context) logging.Logger {
		loggers := make([]logging.Logger, count)
		loggerMap := make(map[logging.Logger]logging.Level, count)
		for i, f := range filtereds {
			l := f.Factory(ic)
			loggers[i] = l
			loggerMap[l] = f.Level
		}
		var contextLogger logging.Logger
		if cur != nil {
			if contextLogger = cur(ic); contextLogger != nil {
				loggers[count-1] = contextLogger
			}
		}
		f := func(logger logging.Logger, level logging.Level) bool {
			if l, ok := loggerMap[logger]; ok {
				return level >= l
			}
			if contextLogger != nil {
				return logging.IsLogging(ic, level)
			}
			return false
		}
		return &teeImpl{f, loggers}
	})
}
