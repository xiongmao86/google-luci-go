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

//go:build unix
// +build unix

package streamclient

import (
	"fmt"
	"io/ioutil"
	"net"
	"os"
	"path/filepath"
	"testing"

	"go.chromium.org/luci/common/system/unixsock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestUnixClient(t *testing.T) {
	t.Parallel()

	ftt.Run(`test unix`, t, func(t *ftt.Test) {
		defer timebomb()()

		ctx, cancel := mkTestCtx()
		defer cancel()

		f, err := ioutil.TempFile("", "")
		assert.NoErr(t, err)
		name := f.Name()
		assert.NoErr(t, f.Close())
		assert.NoErr(t, os.Remove(name))

		dataChan := acceptOne(func() (net.Listener, error) {
			var lc net.ListenConfig
			return lc.Listen(ctx, "unix", name)
		})
		client, err := New("unix:"+name, "")
		assert.NoErr(t, err)

		runWireProtocolTest(ctx, t, dataChan, client, true)
	})

	ftt.Run(`test unix with long path`, t, func(t *ftt.Test) {
		defer timebomb()()

		ctx, cancel := mkTestCtx()
		defer cancel()

		tmp := t.TempDir()
		longDir := tmp
		for i := 0; i < 20; i++ {
			longDir = filepath.Join(longDir, "0123456789")
		}
		assert.NoErr(t, os.MkdirAll(longDir, 0777))
		f, err := ioutil.TempFile(longDir, "")
		assert.NoErr(t, err)
		name := f.Name()
		assert.NoErr(t, f.Close())
		assert.NoErr(t, os.Remove(name))

		short, cleanUp, err := unixsock.Shorten(name)
		assert.NoErr(t, err)
		fmt.Println("short in test", short)
		defer cleanUp()

		dataChan := acceptOne(func() (net.Listener, error) {
			var lc net.ListenConfig
			return lc.Listen(ctx, "unix", short)
		})
		client, err := New("unix:"+name, "")
		assert.NoErr(t, err)

		runWireProtocolTest(ctx, t, dataChan, client, true)
	})

	ftt.Run(`test unix with wrong long path`, t, func(t *ftt.Test) {
		defer timebomb()()

		ctx, cancel := mkTestCtx()
		defer cancel()

		// Path used for listening.
		f, err := ioutil.TempFile("", "")
		assert.NoErr(t, err)
		name := f.Name()
		assert.NoErr(t, f.Close())
		assert.NoErr(t, os.Remove(name))

		// Wrong path used for dialing.
		tmp := t.TempDir()
		longDir := tmp
		for i := 0; i < 20; i++ {
			longDir = filepath.Join(longDir, "0123456789")
		}
		assert.NoErr(t, os.MkdirAll(longDir, 0777))
		wf, err := ioutil.TempFile(longDir, "")
		assert.NoErr(t, err)
		wName := wf.Name()
		assert.NoErr(t, wf.Close())

		_ = acceptOne(func() (net.Listener, error) {
			var lc net.ListenConfig
			return lc.Listen(ctx, "unix", name)
		})
		_, err = New("unix:"+wName, "")
		assert.That(t, err, should.ErrLike("not a named pipe"))
	})
}
