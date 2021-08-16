package model

import (
	"context"
	"testing"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
)

func TestMakeGroupKey(t *testing.T) {
	t.Parallel()
	Convey("Testing GetAuthGroup", t, func() {
		c := memory.Use(context.Background())

		k := datastore.MakeKey(c, "AuthGlobalConfig", "root", "AuthGroup", "administrators")

		So(k, ShouldEqual, datastore.Key{})
	})
}
