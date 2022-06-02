package protowalk

import (
	"testing"

	. "github.com/smartystreets/goconvey/convey"
)

func TestRecurseAttr(t *testing.T) {
	t.Parallel()

	Convey(`RecurseAttr`, t, func() {
		Convey(`isMap`, func() {
			So(recurseNone.isMap(), ShouldBeFalse)
			So(recurseOne.isMap(), ShouldBeFalse)
			So(recurseRepeated.isMap(), ShouldBeFalse)

			So(recurseMapKind.isMap(), ShouldBeTrue)
			So(recurseMapBool.isMap(), ShouldBeTrue)
			So(recurseMapInt.isMap(), ShouldBeTrue)
			So(recurseMapUint.isMap(), ShouldBeTrue)
			So(recurseMapString.isMap(), ShouldBeTrue)
		})

		Convey(`update`, func() {
			r := recurseNone

			Convey(`OK`, func() {
				So(r.update(recurseOne), ShouldBeTrue)
				So(r, ShouldEqual, recurseOne)
				So(r.update(recurseOne), ShouldBeTrue)
				So(r, ShouldEqual, recurseOne)
			})

			Convey(`bad`, func() {
				So(r.update(recurseOne), ShouldBeTrue)
				So(r, ShouldEqual, recurseOne)
				So(func() { r.update(recurseRepeated) }, ShouldPanic)
			})
		})
	})

}

func TestProcessAttr(t *testing.T) {
	t.Parallel()

	Convey(`ProcessAttr`, t, func() {
		Convey(`applies`, func() {
			So(ProcessNever.applies(false), ShouldBeFalse)
			So(ProcessNever.applies(true), ShouldBeFalse)

			So(ProcessSet.applies(false), ShouldBeFalse)
			So(ProcessSet.applies(true), ShouldBeTrue)

			So(ProcessUnset.applies(false), ShouldBeTrue)
			So(ProcessUnset.applies(true), ShouldBeFalse)

			So(ProcessAlways.applies(false), ShouldBeTrue)
			So(ProcessAlways.applies(true), ShouldBeTrue)
		})

		Convey(`Valid`, func() {
			So(ProcessNever.Valid(), ShouldBeTrue)
			So(ProcessSet.Valid(), ShouldBeTrue)
			So(ProcessUnset.Valid(), ShouldBeTrue)
			So(ProcessAlways.Valid(), ShouldBeTrue)

			So(ProcessAttr(217).Valid(), ShouldBeFalse)
		})
	})

}
