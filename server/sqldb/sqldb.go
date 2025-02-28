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

package sqldb

import (
	"context"
	"database/sql"
	"flag"
	"fmt"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/module"
	"go.chromium.org/luci/server/secrets"
)

// ModuleName can be used to refer to this module when declaring dependencies.
var ModuleName = module.RegisterName("go.chromium.org/luci/server/sqldb")

// ModuleOptions are the options for SQLDB.
type ModuleOptions struct {
	// SQLDriver is the driver, e.g. "pgx"
	SQLDriver           string
	// SQLDBPasswordSecret is a secret-manager managed secret if using the sm:// protocol
	// For local stuff use devsecret://<base64> or devsecret-text://<normal text>
	SQLDBPasswordSecret string
	// SQLDBUser is the user.
	SQLDBUser           string
	// SQLDBDatabase is the database name.
	SQLDBDatabase       string
	// SQLDBHost is the host.
	SQLDBHost           string
	// SQLDBPort is the port.
	SQLDBPort           int
}

// Register registers some flags.
func (o *ModuleOptions) Register(f *flag.FlagSet) {
	f.StringVar(
		&o.SQLDriver,
		"sql-driver",
		o.SQLDriver,
		`Any SQL driver.`,
	)
	f.StringVar(
		&o.SQLDBPasswordSecret,
		"sqldb-password-secret",
		o.SQLDBPasswordSecret,
		`Either sm://<project>/<secret> or devsecret:// or devseceret-text://<value>`,
	)
	f.StringVar(
		&o.SQLDBUser,
		"sqldb-user",
		o.SQLDBUser,
		`user`,
	)
	f.StringVar(
		&o.SQLDBDatabase,
		"sqldb-database",
		o.SQLDBDatabase,
		`database`,
	)
	f.StringVar(
		&o.SQLDBHost,
		"sqldb-host",
		o.SQLDBHost,
		`host`,
	)
	f.IntVar(
		&o.SQLDBPort,
		"sqldb-port",
		o.SQLDBPort,
		`port`,
	)
}

// makeDBURI makes a DB URI. Wow.
func makeDBURI(opts *ModuleOptions, password string) (string, error) {
	if opts.SQLDBUser == "" {
		return "", errors.New("missing user")
	}
	if opts.SQLDBDatabase == "" {
		return "", errors.New("missing database")
	}
	if opts.SQLDBHost == "" {
		return "", errors.New("missing host")
	}
	if opts.SQLDBPort == 0 {
		return "", errors.New("missing port")
	}
	const format = "user=%s password=%s database=%s host=%s port=%d"
	out := fmt.Sprintf(format, opts.SQLDBUser, password, opts.SQLDBDatabase, opts.SQLDBHost, opts.SQLDBPort)
	return out, nil
}

// NewModule makes a new module.
func NewModule(opts *ModuleOptions) module.Module {
	if opts == nil {
		opts = &ModuleOptions{}
	}
	return &sqlDBModule{opts: opts}
}

type sqlDBModule struct {
	opts *ModuleOptions
}

// Name returns the unique name of this module.
func (*sqlDBModule) Name() module.Name {
	return ModuleName
}

// Dependencies returns our dependencies. We always depend on secretmanager because the prod
// path for the module uses it to store the password.
func (*sqlDBModule) Dependencies() []module.Dependency {
	return []module.Dependency{
		module.RequiredDependency(secrets.ModuleName),
	}
}

// Initialize validates our options, creates a new database connection, and puts it in the context for others to use.
func (m *sqlDBModule) Initialize(ctx context.Context, _ module.Host, _ module.HostOptions) (context.Context, error) {
	// Pedantically check that we've specified everything on the command line
	if m.opts.SQLDriver == "" {
		return nil, errors.New(`must specify sql driver via -sql-driver, for example "pgx"`)
	}
	if m.opts.SQLDBPasswordSecret == "" {
		return nil, errors.New("must specify password secret via -sqldb-password-secret")
	}
	if m.opts.SQLDBUser == "" {
		return nil, errors.New("must specify user via -sqldb-user")
	}
	if m.opts.SQLDBDatabase == "" {
		return nil, errors.New(`must specify database via -sqldb-database, for example "postgres" or "console_db"`)
	}
	if m.opts.SQLDBHost == "" {
		return nil, errors.New("must specify host via -sqldb-host")
	}
	if m.opts.SQLDBPort == 0 {
		return nil, errors.New("must specify port via -sqldb-port")
	}

	secretStore := secrets.CurrentStore(ctx)
	passwordSecret, err := secretStore.StoredSecret(ctx, m.opts.SQLDBPasswordSecret)
	if err != nil {
		return nil, errors.Annotate(err, "initializing sqldb module: getting secret").Err()
	}
	dbURI, err := makeDBURI(m.opts, string(passwordSecret.Active))
	if err != nil {
		return nil, errors.Annotate(err, "initializing sqldb module: constructing URI").Err()
	}

	dbConn, err := sql.Open(m.opts.SQLDriver, dbURI)
	if err != nil {
		return nil, errors.Annotate(err, "initializing sqldb module: connecting to database").Err()
	}

	return UseDB(ctx, dbWrapper{dbConn}), nil
}

// NewModuleFromFlags is a variant of NewModule that initializes options through
// command line flags.
//
// Calling this function registers flags in flag.CommandLine. They are usually
// parsed in server.Main(...).
func NewModuleFromFlags() module.Module {
	opts := &ModuleOptions{}
	opts.Register(flag.CommandLine)
	return NewModule(opts)
}
