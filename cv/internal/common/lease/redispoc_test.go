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
	"testing"
	"text/template"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gomodule/redigo/redis"

	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/data/rand/mathrand"
	"go.chromium.org/luci/common/errors"

	"go.chromium.org/luci/cv/internal/cvtesting"
	"go.chromium.org/luci/server/redisconn"

	. "github.com/smartystreets/goconvey/convey"
	. "go.chromium.org/luci/common/testing/assertions"
)

func TestRedisLeasingFeasibility(t *testing.T) {
	t.Parallel()
	Convey("", t, func() {
		ct := &cvtesting.Test{}
		ctx, cancel := ct.SetUp()
		defer cancel()
		now := clock.Now(ctx)

		s, err := miniredis.Run()
		So(err, ShouldBeNil)
		defer s.Close()
		ctx = redisconn.UsePool(ctx, &redis.Pool{
			Dial: func() (redis.Conn, error) {
				return redis.Dial("tcp", s.Addr())
			},
		})
		holder := fmt.Sprintf("holder/%x", mathrand.Int63(ctx))

		payload := make([]byte, 100)
		_, err = mathrand.Read(ctx, payload)
		So(err, ShouldBeNil)

		var rid ResourceID = "slot/testtask/runid1"
		a := Application{
			ResourceID: rid,
			Holder:     holder,
			Payload:    payload,
			ExpireTime: now.Add(5 * time.Second),
		}
		l, err := ApplyRedis(ctx, a)
		So(err, ShouldBeNil)
		So(l, ShouldNotBeNil)
		So(l.ResourceID, ShouldEqual, rid)
		So(l.Holder, ShouldEqual, holder)
		So(l.ExpireTime.After(now), ShouldBeTrue)
		So(l.Payload, ShouldResemble, payload)

		l, err = LoadRedis(ctx, rid)
		So(err, ShouldBeNil)
		So(l, ShouldNotBeNil)
		So(l.ResourceID, ShouldEqual, rid)
		So(l.Holder, ShouldEqual, holder)
		So(l.ExpireTime.After(now), ShouldBeTrue)
		So(l.Payload, ShouldResemble, payload)

		ct.Clock.Add(time.Second)
		now = clock.Now(ctx)
		holder2 := fmt.Sprintf("holder/%x", mathrand.Int63(ctx))
		payload2 := make([]byte, 100)
		_, err = mathrand.Read(ctx, payload2)
		So(err, ShouldBeNil)

		b := Application{
			ResourceID: rid,
			Holder:     holder2,
			Payload:    payload2,
			ExpireTime: now.Add(10 * time.Second),
		}
		l2, err := ApplyRedis(ctx, b)
		So(l2, ShouldBeNil)
		So(err, ShouldErrLike, "is currently leased")

		// Simulate race by bypassing the LoadRedis() and TryApply() logic
		l2, err = applyLease(ctx, &Lease{
			ResourceID: b.ResourceID,
			Holder:     b.Holder,
			Payload:    b.Payload,
			ExpireTime: b.ExpireTime,
			Token:      []byte{1, 2, 3, 4, 5, 6, 7, 8},
		})
		So(l2, ShouldBeNil)
		So(err, ShouldErrLike, "the existing lease is not expired")

		ct.Clock.Add(5 * time.Second)
		now = clock.Now(ctx)
		l2, err = ApplyRedis(ctx, b)
		So(err, ShouldBeNil)
		So(l2, ShouldNotBeNil)
		So(l2.ResourceID, ShouldEqual, rid)
		So(l2.Holder, ShouldEqual, holder2)
		So(l2.ExpireTime.After(now), ShouldBeTrue)
		So(l2.Payload, ShouldResemble, payload2)

		Convey("extend successfully", func() {
			ct.Clock.Add((4 * time.Second))
			So(l2.ExtendRedis(ctx, 10*time.Second), ShouldBeNil)
		})

		Convey("cancel successfully", func() {
			So(l2.TerminateRedis(ctx), ShouldBeNil)
			l, err := LoadRedis(ctx, l2.ResourceID)
			So(l, ShouldBeNil)
			So(err, ShouldBeNil)
		})

		Convey("fail to cancel a cancelled lease", func() {
			So(l2.TerminateRedis(ctx), ShouldBeNil)
			So(l2.TerminateRedis(ctx), ShouldErrLike, "target lease doesn't exist")
		})

		Convey("fail to extend after expiration", func() {
			ct.Clock.Add((6 * time.Second))
			So(l2.ExtendRedis(ctx, 10*time.Second), ShouldErrLike, "can't extend an expired lease")
		})

		Convey("fail to extend if lease does not exist", func() {
			ct.Clock.Add((4 * time.Second))
			So(l2.TerminateRedis(ctx), ShouldBeNil)
			So(l2.ExtendRedis(ctx, 10*time.Second), ShouldErrLike, "target lease doesn't exist")
		})

		Convey("fail to cancel a lease that timed out", func() {
			So(l.TerminateRedis(ctx), ShouldErrLike, "the token does not match")
		})

	})
}

var applyScript = template.Must(template.New("applyScript").Parse(`
  local curr_exp = redis.call("HINCRBY", "{{.ResourceID}}", "ExpireTimeUnixMilli", 0)
  if curr_exp >  {{.Now}} then
    return redis.error_reply("the existing lease is not expired")
  else
    -- the lease is expired, or didn't exist to begin with.
    redis.call("DEL", "{{.ResourceID}}")
  end

  redis.call("HMSET", "{{.ResourceID}}", "Holder", "{{.Holder}}", "PayloadString", "{{.PayloadString}}", "ExpireTimeUnixMilli", {{.ExpireTimeUnixMilli}}, "TokenString", "{{.TokenString}}")
`))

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
	return applyLease(ctx, l)
}

func applyLease(ctx context.Context, l *Lease) (*Lease, error) {
	rl := fromLease(l)
	s := &bytes.Buffer{}
	err := applyScript.Execute(s, map[string]interface{}{
		"Now":                 clock.Now(ctx).UnixMilli(),
		"ResourceID":          rl.ResourceID,
		"Holder":              rl.Holder,
		"PayloadString":       rl.PayloadString,
		"ExpireTimeUnixMilli": rl.ExpireTimeUnixMilli,
		"TokenString":         rl.TokenString,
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
	if rl.Holder == "" {
		return nil, nil
	}
	return rl.AsLease()
}

var extendScript = template.Must(template.New("extendScript").Parse(`
  local curr_exp = redis.call("HINCRBY", "{{.ResourceID}}", "ExpireTimeUnixMilli", 0)
  local curr_token = redis.call("HGET", "{{.ResourceID}}", "TokenString")
  if curr_exp == 0 then
    return redis.error_reply("target lease doesn't exist")
  elseif curr_exp < {{.Now}} then
    return redis.error_reply("the lease is expired")
  elseif curr_token == "{{.ExpectedToken}}" then
    redis.call("HMSET", "{{.ResourceID}}", "Holder", "{{.Holder}}", "PayloadString", "{{.PayloadString}}", "ExpireTimeUnixMilli", {{.ExpireTimeUnixMilli}}, "TokenString", "{{.TokenString}}")
  else
    return redis.error_reply("the resource is already leased")
  end

`))

func (l *Lease) ExtendRedis(ctx context.Context, addition time.Duration) error {
	switch {
	case addition < 0:
		return errors.Reason("expected positive additional duration; got %s", addition).Err()
	case l.Expired(ctx):
		return errors.New("can't extend an expired lease")
	}

	extended := *l
	extended.ExpireTime = l.ExpireTime.UTC().Add(addition).Truncate(time.Millisecond)
	extended.Token = make([]byte, tokenLen)
	if _, err := mathrand.Read(ctx, extended.Token); err != nil {
		return errors.Annotate(err, "failed to generate token for the extension").Err()
	}

	el := fromLease(&extended)
	ol := fromLease(l)
	s := &bytes.Buffer{}
	err := extendScript.Execute(s, map[string]interface{}{
		"Now":                 clock.Now(ctx).UnixMilli(),
		"ResourceID":          el.ResourceID,
		"Holder":              el.Holder,
		"PayloadString":       el.PayloadString,
		"ExpireTimeUnixMilli": el.ExpireTimeUnixMilli,
		"TokenString":         el.TokenString,
		"ExpectedToken":       ol.TokenString,
	})
	if err != nil {
		return err
	}

	c, err := redisconn.Get(ctx)
	if err != nil {
		return err
	}

	_, err = redis.NewScript(0, s.String()).Do(c)
	if err != nil {
		return err
	}
	return nil
}

var terminateScript = template.Must(template.New("terminateScript").Parse(`
  local curr_exp = redis.call("HINCRBY", "{{.ResourceID}}", "ExpireTimeUnixMilli", 0)
  local curr_token = redis.call("HGET", "{{.ResourceID}}", "TokenString")
  if curr_exp == 0 then
    return redis.error_reply("target lease doesn't exist")
  elseif curr_token == "{{.ExpectedToken}}" then
  	redis.call("DEL", "{{.ResourceID}}")
  else
    return redis.error_reply("the token does not match")
  end
`))

func (l *Lease) TerminateRedis(ctx context.Context) error {
	tl := fromLease(l)
	s := &bytes.Buffer{}
	err := terminateScript.Execute(s, map[string]interface{}{
		"Now":                 clock.Now(ctx).UnixMilli(),
		"ResourceID":          tl.ResourceID,
		"ExpireTimeUnixMilli": tl.ExpireTimeUnixMilli,
		"ExpectedToken":       tl.TokenString,
	})
	if err != nil {
		return err
	}

	c, err := redisconn.Get(ctx)
	if err != nil {
		return err
	}

	_, err = redis.NewScript(0, s.String()).Do(c)
	if err != nil {
		return err
	}
	return nil
}

// Convert to-and-fro redis compatible representation.
type redisLease struct {
	ResourceID, Holder, PayloadString, TokenString string
	ExpireTimeUnixMilli                            int64
}

func fromLease(l *Lease) *redisLease {
	return &redisLease{
		Holder:              l.Holder,
		ResourceID:          string(l.ResourceID),
		PayloadString:       base64.StdEncoding.EncodeToString(l.Payload),
		TokenString:         base64.StdEncoding.EncodeToString(l.Token),
		ExpireTimeUnixMilli: l.ExpireTime.UnixMilli(),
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
	ret.ExpireTime = time.UnixMilli(rl.ExpireTimeUnixMilli)
	return ret, nil
}
