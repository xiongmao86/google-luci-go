// Copyright 2023 The LUCI Authors.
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

package assert_test

import (
	"errors"
	"fmt"
	"testing"

	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/testing/assert"
	"go.chromium.org/luci/common/testing/assert/should"
	"google.golang.org/protobuf/proto"
)

func TestAssertions(t *testing.T) {
	assert.Check(t, float32(100.0), should.AlmostEqual[float32](120.1))

	assert.Check(t, "nerd", should.AlmostEqual(120.1))

	assert.Check(t, "hello world", should.HaveLength(20))

	var pb proto.Message
	pb = &buildbucketpb.Build{Id: 123456789}
	assert.Check(t, pb, should.Resemble(&buildbucketpb.Acl{}))

	i := 100
	o := 100
	assert.Check(t, &i, should.Equal(&o))

	var err error
	assert.Check(t, err, should.BeZero)
	assert.Check(t, err, should.BeNil)
	assert.Check(t, 100, should.NotBeNil)

	err = fmt.Errorf("waka waka")
	assert.Check(t, err, should.NotBeNil)
	assert.Check(t, err, should.ErrLike("wonkka"))
	assert.Check(t, err, should.ErrLike(fmt.Errorf("norp")))

	type myString string
	assert.Check(t, myString("herpderp"), should.HaveSuffix("derp"))
	assert.Check(t, 100, should.HaveSuffix("derp"))

	type myMap map[myString]int
	mm := myMap{}
	assert.Check(t, mm, should.ContainKey("hi"))

	mm["hi"] = 10
	assert.Check(t, mm, should.ContainKey("hi"))

	assert.Check(t, func() {
		panic("nerds")
	}, should.Panic)

	assert.Check(t, func() {
		panic("nerds")
	}, should.PanicLike(errors.New("neerds")))
}
