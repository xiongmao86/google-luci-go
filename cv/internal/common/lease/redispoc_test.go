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

package lease

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"math/rand"
	"testing"
	"text/template"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/server/redisconn"

	"go.chromium.org/luci/cv/internal/cvtesting"

	. "github.com/smartystreets/goconvey/convey"
)

func TestRedisLeasingFeasibility(t *testing.T) {
	t.Parallel()
	Convey("", t, func() {
		ct := &cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		s, err := miniredis.Run()
		So(err, ShouldBeNil)
		defer s.Close()
		ctx = redisconn.UsePool(ctx, &redis.Pool{
			Dial: func() (redis.Conn, error) {
				return redis.Dial("tcp", s.Addr())
			},
		})
		holder := fmt.Sprintf("holder/%x", rand.Uint64())
		payload := make([]byte, 100)
		_, err = rand.Read(payload)
		So(err, ShouldBeNil)
		var rid ResourceID = "slot/testtask/runid1"
		a := Application{
			ResourceID: rid,
			Holder:     holder,
			Payload:    payload,
			ExpireTime: time.Now().Add(time.Second),
		}
		l, err := ApplyRedis(ctx, a)
		So(err, ShouldBeNil)
		So(l, ShouldNotBeNil)
		So(l.ResourceID, ShouldEqual, rid)
		So(l.Holder, ShouldEqual, holder)
		So(l.ExpireTime.After(time.Now()), ShouldBeTrue)
		So(l.Payload, ShouldResemble, payload)

		l, err = LoadRedis(ctx, rid)
		So(err, ShouldBeNil)
		So(l, ShouldNotBeNil)
		So(l.ResourceID, ShouldEqual, rid)
		So(l.Holder, ShouldEqual, holder)
		So(l.ExpireTime.After(time.Now()), ShouldBeTrue)
		So(l.Payload, ShouldResemble, payload)
	})
}

// TODO: "transactionally" check that the current lease (if any) is expired.
var applyScript = template.Must(template.New("applyScript").Parse(`
  redis.call("HMSET", "{{.ResourceID}}", "Holder", "{{.Holder}}", "PayloadString", "{{.PayloadString}}", "ExpireTimeUnix", {{.ExpireTimeUnix}}, "TokenString", "{{.TokenString}}")
`))

func newToken() []byte {
	ret := make([]byte, 16)
	if _, err := rand.Read(ret); err != nil {
		panic(errors.Annotate(err, "generating new token").Err())
	}
	return ret
}

func ApplyRedis(ctx context.Context, app Application) (*Lease, error) {
	if err := app.validate(ctx); err != nil {
		return nil, err
	}

	current, err := LoadRedis(ctx, app.ResourceID)
	if err != nil {
		return nil, err
	}

	l, err := bareTryApply(ctx, current, app)
	if err != nil {
		return nil, err
	}

	rl := fromLease(l)
	s := &bytes.Buffer{}
	err = applyScript.Execute(s, map[string]interface{}{
		"ResourceID":     rl.ResourceID,
		"Holder":         rl.Holder,
		"PayloadString":  rl.PayloadString,
		"ExpireTimeUnix": rl.ExpireTimeUnix,
		"TokenString":    rl.TokenString,
	})
	if err != nil {
		return nil, err
	}

	c, err := redisconn.Get(ctx)
	if err != nil {
		return nil, err
	}

	_, err = redis.NewScript(0, s.String()).Do(c)
	if err != nil {
		return nil, err
	}
	return LoadRedis(ctx, ResourceID(rl.ResourceID))
}

func LoadRedis(ctx context.Context, rid ResourceID) (*Lease, error) {
	c, err := redisconn.Get(ctx)
	if err != nil {
		return nil, err
	}
	rl := &redisLease{ResourceID: string(rid)}
	vals, err := redis.Values(c.Do("HGETALL", rid))
	if err != nil {
		return nil, err
	}
	if err := redis.ScanStruct(vals, rl); err != nil {
		return nil, err
	}
	return rl.AsLease()
}

// Convert to-and-fro redis compatible representation.
type redisLease struct {
	ResourceID, Holder, PayloadString, TokenString string
	ExpireTimeUnix                                 int64
}

func fromLease(l *Lease) *redisLease {
	return &redisLease{
		Holder:         l.Holder,
		ResourceID:     string(l.ResourceID),
		PayloadString:  base64.StdEncoding.EncodeToString(l.Payload),
		TokenString:    base64.StdEncoding.EncodeToString(l.Token),
		ExpireTimeUnix: l.ExpireTime.Unix(),
	}
}

func (rl *redisLease) AsLease() (*Lease, error) {
	ret := &Lease{}
	var err error
	ret.ResourceID = ResourceID(rl.ResourceID)
	ret.Holder = rl.Holder
	ret.Payload, err = base64.StdEncoding.DecodeString(rl.PayloadString)
	if err != nil {
		return nil, err
	}
	ret.Token, err = base64.StdEncoding.DecodeString(rl.TokenString)
	if err != nil {
		return nil, err
	}
	ret.ExpireTime = time.Unix(rl.ExpireTimeUnix, 0)
	return ret, nil
}
