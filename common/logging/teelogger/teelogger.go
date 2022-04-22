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

// isLogging specifies if message is expeted to be logged.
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
	for _, logger := range t.l {
		if t.f == nil || t.f(logger, level) {
			logger.LogCall(level, calldepth+1, f, args)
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
	Logger logging.Logger
	Level  logging.Level
}

// UseFiltered adds a tee logger to the context, using the logger factory in
// the context, as well as the other loggers produced by given filtereds.
//
// The logger instance bound to context is used with level provided by context.
func UseFiltered(ctx context.Context, filtereds ...Filtered) context.Context {
	cur := logging.GetFactory(ctx)
	var loggers []logging.Logger
	if cur != nil {
		loggers = make([]logging.Logger, len(filtereds))
	} else {
		loggers = make([]logging.Logger, len(filtereds)+1)
	}
	loggerMap := make(map[logging.Logger]logging.Level, len(filtereds))
	for i, f := range filtereds {
		loggers[i] = f.Logger
		loggerMap[f.Logger] = f.Level
	}
	return logging.SetFactory(ctx, func(ic context.Context) logging.Logger {
		if cur != nil {
			loggers = append(loggers, cur(ic))
		}
		f := func(logger logging.Logger, level logging.Level) bool {
			if l, ok := loggerMap[logger]; ok {
				return level >= l
			}
			if cur != nil {
				return logging.IsLogging(ic, level)
			}
			return false
		}
		return &teeImpl{f, loggers}
	})
}
