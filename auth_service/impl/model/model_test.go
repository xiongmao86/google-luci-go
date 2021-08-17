package model

import (
	"context"
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
)

func TestGetAuthGroup(t *testing.T) {
	t.Parallel()
	Convey("Testing GetAuthGroup", t, func() {
		c := memory.Use(context.Background())
		authVersionedEntityMixin := &AuthVersionedEntityMixin{
			ModifiedTS:    time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC),
			ModifiedBy:    "test-account",
			AuthDBRev:     1337,
			AuthDBPrevRev: 0,
		}
		authGroup := &AuthGroup{
			ID:                       "test-auth-group-1",
			Parent:                   getAuthGlobalConfigKey(c),
			AuthVersionedEntityMixin: *authVersionedEntityMixin,
			Members: [][]byte{
				[]byte("member1"),
				[]byte("member2"),
			},
			Globs: [][]byte{
				[]byte("member1@example.com"),
				[]byte("member2@example.com"),
			},
			Nested: []string{
				"test/group-2",
			},
			Description: "This is a test auth group.",
			Owners:      "test-auth-group",
			CreatedTS:   time.Date(2021, time.August, 16, 15, 20, 0, 0, time.UTC),
			CreatedBy:   []byte("test-user"),
		}
		err := datastore.Put(c, authGroup)
		So(err, ShouldBeNil)

		actual, err := GetAuthGroup(c, "test-auth-group-1")
		So(err, ShouldBeNil)

		So(actual, ShouldResemble, authGroup)
	})
}

func TestGetAllAuthGroups(t *testing.T) {
	t.Parallel()
	Convey("Testing GetAuthGroup", t, func() {
		c := memory.Use(context.Background())
		// datastore.GetTestable(c).AutoIndex(true)
		datastore.GetTestable(c).Consistent(true)
		authVersionedEntityMixin := &AuthVersionedEntityMixin{
			ModifiedTS:    time.Date(2021, time.August, 16, 12, 20, 0, 0, time.UTC),
			ModifiedBy:    "test-account",
			AuthDBRev:     1337,
			AuthDBPrevRev: 0,
		}
		authGroups := []*AuthGroup{
			{
				Kind:                     "AuthGroup",
				ID:                       "test-auth-group-1",
				Parent:                   getAuthGlobalConfigKey(c),
				AuthVersionedEntityMixin: *authVersionedEntityMixin,
				Members: [][]byte{
					[]byte("member1"),
					[]byte("member2"),
				},
				Globs: [][]byte{
					[]byte("member1@example.com"),
					[]byte("member2@example.com"),
				},
				Nested: []string{
					"test/group-2",
				},
				Description: "This is a test auth group.",
				Owners:      "test-auth-group",
				CreatedTS:   time.Date(2021, time.August, 16, 15, 20, 0, 0, time.UTC),
				CreatedBy:   []byte("test-user"),
			}, {
				Kind:                     "AuthGroup",
				ID:                       "test-auth-group-2",
				Parent:                   getAuthGlobalConfigKey(c),
				AuthVersionedEntityMixin: *authVersionedEntityMixin,
				Members: [][]byte{
					[]byte("member3"),
				},
				Globs: [][]byte{
					[]byte("member3@example.com"),
				},
				Nested: []string{
					"test/group-2",
				},
				Description: "This is another test auth group.",
				Owners:      "test-auth-group-1",
				CreatedTS:   time.Date(2021, time.August, 16, 15, 20, 0, 0, time.UTC),
				CreatedBy:   []byte("test-user"),
			}, {
				Kind:                     "AuthGroup",
				ID:                       "test-auth-group-3",
				Parent:                   getAuthGlobalConfigKey(c),
				AuthVersionedEntityMixin: *authVersionedEntityMixin,
				Members: [][]byte{
					[]byte("member4"),
					[]byte("member5"),
					[]byte("member6"),
				},
				Globs: [][]byte{
					[]byte("member@example.com"),
				},
				Nested: []string{
					"auth/group-3",
				},
				Description: "Yet another test auth group.",
				Owners:      "test-auth-group-1",
				CreatedTS:   time.Date(2021, time.August, 16, 15, 20, 0, 0, time.UTC),
				CreatedBy:   []byte("test-user"),
			}, {
				Kind:                     "AuthGroup",
				ID:                       "test-auth-group-4",
				Parent:                   getAuthGlobalConfigKey(c),
				AuthVersionedEntityMixin: *authVersionedEntityMixin,
				Members: [][]byte{
					[]byte("member4"),
					[]byte("member5"),
					[]byte("member6"),
				},
				Globs: [][]byte{
					[]byte("member@example.com"),
					[]byte("member5@example.com"),
				},
				Nested: []string{
					"test-auth-group-3",
				},
				Description: "Group to test AuthGroup.",
				Owners:      "test-auth-group-2",
				CreatedTS:   time.Date(2021, time.August, 16, 15, 20, 0, 0, time.UTC),
				CreatedBy:   []byte("test-user"),
			},
		}
		for _, group := range authGroups {
			err := datastore.Put(c, group)
			So(err, ShouldBeNil)
		}
		actual, err := GetAllAuthGroups(c)
		So(err, ShouldBeNil)
		So(len(actual), ShouldEqual, len(authGroups))
		for ind, actualGroup := range actual {
			So(actualGroup, ShouldResemble, authGroups[ind])
		}
	})
}
