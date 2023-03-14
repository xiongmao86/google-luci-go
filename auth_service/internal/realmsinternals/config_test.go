package realmsinternals

import (
	"context"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/auth_service/impl/model"
	"go.chromium.org/luci/config"
	"go.chromium.org/luci/config/cfgclient"
	"go.chromium.org/luci/config/impl/memory"
	"go.chromium.org/luci/gae/filter/txndefer"
	gaemem "go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
)

var (
	testModifiedTS = time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC)
)

func testAuthVersionedEntityMixin() model.AuthVersionedEntityMixin {
	return model.AuthVersionedEntityMixin{
		ModifiedTS:    testModifiedTS,
		ModifiedBy:    "user:test-modifier@example.com",
		AuthDBRev:     1337,
		AuthDBPrevRev: 1336,
	}
}

func TestGetConfigs(t *testing.T) {
	Convey("projects with config", t, func() {
		ctx := gaemem.Use(context.Background())
		ctx = cfgclient.Use(ctx, memory.New(map[config.Set]memory.Files{
			"projects/a": {"realms-dev.cfg": ""},
			"projects/b": {},
			"projects/c": {"realms.cfg": ""},
			"projects/d": {"realms-dev.cfg": ""},
			CriaDev:      {"realms-dev.cfg": ""},
		}))
		datastore.GetTestable(ctx).AutoIndex(true)
		datastore.GetTestable(ctx).Consistent(true)
		ctx = txndefer.FilterRDS(ctx)
		datastore.Put(ctx, &model.AuthProjectRealms{
			AuthVersionedEntityMixin: testAuthVersionedEntityMixin(),
			Kind:                     "AuthProjectRealms",
			ID:                       "test",
			Parent:                   model.RootKey(ctx),
			Realms:                   []byte{},
			ConfigRev:                "123",
		})
		projectRealmsKey := func(ctx context.Context, project string) *datastore.Key {
			return datastore.NewKey(ctx, "AuthProjectRealms", project, 0, model.RootKey(ctx))
		}
		datastore.Put(ctx, &model.AuthProjectRealmsMeta{
			Kind:         "AuthProjectRealmsMeta",
			ID:           "meta",
			Parent:       projectRealmsKey(ctx, "test"),
			ConfigRev:    "123",
			ConfigDigest: "test-digest",
			ModifiedTS:   testModifiedTS,
		})

		latestExpected := []*RealmsCfgRev{
			{
				projectId:    "@internal",
				configRev:    "b7023bbc12309a293fe981ebb3d4cd8ece825891",
				configDigest: "v2:473a0f4c3be8a93681a267e3b1e9a7dcda1185436fe141f7749120a303721813",
				configBody:   []byte{},
				permsRev:     "",
			},
			{
				projectId:    "a",
				configRev:    "b7023bbc12309a293fe981ebb3d4cd8ece825891",
				configDigest: "v2:473a0f4c3be8a93681a267e3b1e9a7dcda1185436fe141f7749120a303721813",
				configBody:   []byte{},
				permsRev:     "",
			},
			{
				projectId:    "d",
				configRev:    "b7023bbc12309a293fe981ebb3d4cd8ece825891",
				configDigest: "v2:473a0f4c3be8a93681a267e3b1e9a7dcda1185436fe141f7749120a303721813",
				configBody:   []byte{},
				permsRev:     "",
			},
		}

		storedExpected := []*RealmsCfgRev{
			{
				projectId:    "meta",
				configRev:    "123",
				configDigest: "test-digest",
			},
		}

		latest, stored, err := getConfigs(ctx,
			func(ctx context.Context) string { return "realms-dev.cfg" },
			func(ctx context.Context) bool { return true })
		So(err, ShouldBeNil)
		So(latest, ShouldResemble, latestExpected)
		So(stored, ShouldResemble, storedExpected)
	})

}
