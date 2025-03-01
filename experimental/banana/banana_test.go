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

package banana_test

import (
	"testing"
	"time"

	"go.chromium.org/luci/experimental/banana"
)

func TestDBInteraction(t *testing.T) {
	ph, port, err := banana.StartPostgres()
	defer banana.StopPostgres(ph)
	if err != nil {
		panic(err)
	}

	// Wait for the DB to be ready. There has to be a better way to do this.
	time.Sleep(time.Second)

	client, err := banana.MakePostgresConnection(port)
	if err != nil {
		t.Error(err)
	}

	if _, err := client.Exec(`create database cat;`); err != nil {
		t.Error(err)
	}
	if _, err := client.Exec(`drop database cat;`); err != nil {
		t.Error(err)
	}
}
