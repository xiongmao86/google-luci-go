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

package experimentscli

import (
	"context"
	"fmt"
	"os"

	"cloud.google.com/go/spanner"
	"github.com/maruel/subcommands"
	"google.golang.org/api/option"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/auth/client/authcli"
	"go.chromium.org/luci/common/data/text"
	"go.chromium.org/luci/common/logging"
)

// ExitCodeCommandFailure indicates that a given command failed due to internal errors
// or invalid input parameters.
const ExitCodeCommandFailure = 123

// baseCommandRun provides common command run functionality.
// All rdb subcommands must embed it directly or indirectly.
type baseCommandRun struct {
	subcommands.CommandRunBase
	authFlags     authcli.Flags
	loggingConfig logging.Config

	database         string
	fallbackDatabase string
}

func (r *baseCommandRun) RegisterGlobalFlags(p Params) {
	r.Flags.StringVar(&r.database, "database", "", text.Doc(`
		The Spanner database to use. Format: projects/{CLOUD_PROJECT_ID}/instances/{INSTANCE_ID}/databases/{DATABASE_ID}.
	`))
	r.fallbackDatabase = p.DefaultDatabase

	r.authFlags.Register(&r.Flags, p.Auth)
	r.loggingConfig.Level = logging.Info
	r.loggingConfig.AddFlags(&r.Flags)
}

func (r *baseCommandRun) ModifyContext(ctx context.Context) context.Context {
	return r.loggingConfig.Set(ctx)
}

func (r *baseCommandRun) done(err error) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return ExitCodeCommandFailure
	}
	return 0
}

func (r *baseCommandRun) createSpannerClient(ctx context.Context) (*spanner.Client, error) {
	// Create HTTP Client.
	authOpts, err := r.authFlags.Options()
	if err != nil {
		return nil, err
	}
	authOpts.Scopes = append(authOpts.Scopes, spanner.Scope)
	tokenSource, err := auth.NewAuthenticator(ctx, auth.SilentLogin, authOpts).TokenSource()
	if err != nil {
		return nil, err
	}

	database := r.database
	if database == "" {
		database = r.fallbackDatabase
	}
	return spanner.NewClient(ctx, database, option.WithTokenSource(tokenSource))
}
