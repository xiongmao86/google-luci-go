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

package cloudlogger

import (
	"context"
	"fmt"
	"os"

	"go.chromium.org/luci/common/logging"

	cl "cloud.google.com/go/logging"
)

type CloudLogger struct {
	ctx    context.Context
	client *cl.Client
	logger *cl.Logger
	fields map[string]interface{}
}

// Debugf implements the logging.Logger interface.
func (c *CloudLogger) Debugf(format string, args ...interface{}) {
	c.LogCall(logging.Debug, 1, format, args)
}

// Infof implements the logging.Logger interface.
func (c *CloudLogger) Infof(format string, args ...interface{}) {
	c.LogCall(logging.Info, 1, format, args)
}

// Warningf implements the logging.Logger interface.
func (c *CloudLogger) Warningf(format string, args ...interface{}) {
	c.LogCall(logging.Warning, 1, format, args)
}

// Errorf implements the logging.Logger interface.
func (c *CloudLogger) Errorf(format string, args ...interface{}) {
	c.LogCall(logging.Error, 1, format, args)
}

// LogCall implements the logging.Logger interface.
func (c *CloudLogger) LogCall(lvl logging.Level, calldepth int, format string, args []interface{}) {
	log := fmt.Sprintf("dheriot CloudLogger: "+format, args...)
	// TODO make Log async, but handle ctrl-c to flush before exiting
	err := c.logger.LogSync(c.ctx, cl.Entry{Payload: log})
	if err != nil {
		fmt.Printf("Error writing to Cloud Logging: %s\n", err)
	}
}

// Use adds a memory backed Logger to Context, with concrete type
// *CloudLogger. Casting to the concrete type can be used to inspect the
// log output after running a test case, for example.
func Use(ctx context.Context) context.Context {
	return logging.SetFactory(ctx, func(ic context.Context) logging.Logger {

		client, err := cl.NewClient(ctx, "projects/chrome-infra-logs")
		if err == nil {
			// TODO abort?
		}

		var options []cl.LoggerOption
		options = append(options, cl.CommonLabels(map[string]string{
			"dheriot": "hello",
		}))

		// TODO: add CommonResource – which requires detecting the hostname? How does cloudtail do this?

		debugJSONStdout := false
		if debugJSONStdout {
			options = append(options, cl.RedirectAsJSON(os.Stdout))
		}

		logger := client.Logger("dheriot-test", options...)

		if err := client.Ping(ctx); err != nil {
			fmt.Printf("Failed to ping cloud logging: %s\n", err)
		}
		fmt.Printf("Ping success cloud logging: %s\n", err)

		return &CloudLogger{ctx, client, logger, logging.GetFields(ic)}
	})
}
