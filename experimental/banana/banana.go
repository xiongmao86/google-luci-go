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

package banana

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const customizationStanza = `
port = %d
unix_socket_directories = '%s'
`

func StartPostgres() (*os.Process, int, error) {
	versions := []int{15, 16}

	binPath := ""
	for _, version := range versions {
		candidate := fmt.Sprintf("/usr/lib/postgresql/%d/bin", version)
		if _, err := os.Stat(candidate); err != nil {
			continue
		}
		binPath = candidate
	}
	if binPath == "" {
		return nil, 0, errors.New("failed to find postgresql")
	}

	initdb := fmt.Sprintf("%s/%s", binPath, "initdb")
	if _, err := os.Stat(initdb); err != nil {
		return nil, 0, fmt.Errorf("bin dir exists but initdb at %q does not: %w", initdb, err)
	}
	postgres := fmt.Sprintf("%s/%s", binPath, "postgres")
	if _, err := os.Stat(initdb); err != nil {
		return nil, 0, fmt.Errorf("bin dir exists but postgres at %q does not: %w", postgres, err)
	}

	port, err := freePort()
	if err != nil {
		return nil, 0, err
	}

	workdir, err := os.MkdirTemp("", "postgres-temporary-directory-*")
	if err != nil {
		return nil, 0, err
	}

	datadir := fmt.Sprintf("%s/%s", workdir, "data")
	logdir := fmt.Sprintf("%s/%s", workdir, "log")

	if err := os.Mkdir(datadir, 0o700); err != nil {
		return nil, 0, err
	}
	if err := os.Mkdir(logdir, 0o700); err != nil {
		return nil, 0, err
	}

	if err := exec.Command(initdb, datadir).Run(); err != nil {
		return nil, 0, fmt.Errorf("preparing data directory %q: %w", datadir, err)
	}

	path := fmt.Sprintf("%s/postgresql.conf", datadir)

	// TODO panic if the socket directory contains weird characters and we can't put it
	// safely in a postgresql.conf file. Or just escape it properly. one of the two.
	if err := appendToFile(path, fmt.Sprintf(customizationStanza, port, logdir)); err != nil {
		return nil, 0, err
	}

	cmd := exec.Command(postgres, "-D", datadir)
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}
	return cmd.Process, port, nil
}

// StopPostgres stops postgres, although I suppose you could use it misleadingly to kill any process.
func StopPostgres(proc *os.Process) error {
	if proc == nil {
		return nil
	}
	return proc.Kill()
}

func MakePostgresConnection(port int) (*sql.DB, error) {
	return sql.Open("pgx", fmt.Sprintf("postgresql://postgres@localhost:%d/postgres", port))
}

func writeToFile(path string, content string) error {
	fh, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return errors.Join(fh.Close(), err)
	}
	_, err = fh.WriteString(content)
	return errors.Join(fh.Close(), err)
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0, fmt.Errorf("no free port: %w", err)
	}
	defer listener.Close()
	addr := listener.Addr().String()
	segments := strings.Split(addr, ":")
	if len(segments) == 0 {
		panic("internal error in banana.go: valid listener without any :-delimited segments")
	}
	lastSegment := segments[-1+len(segments)]
	n, err := strconv.Atoi(lastSegment)
	if err != nil {
		panic(fmt.Sprintf("internal error in banana.go: last segment %q of address %q is not a valid integer", lastSegment, addr))
	}
	return n, nil
}
