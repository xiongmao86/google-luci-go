package convey_test

import (
	"testing"

	"github.com/smartystreets/goconvey/v2/convey"
)

func TestConvey(t *testing.T) {
	t.Parallel()

	order := []string{}

	convey.That("root", t, func(t *convey.Test) {
		order = append(order, "ROOT:"+t.Name())

		t.That("something", func(t *convey.Test) {
			order = append(order, "SOMETHING:"+t.Name())

			convey.ConveyEachNow(t, []string{"a", "b", "c"}, func(t *convey.Test, s string) {
				order = append(order, "TABLE:"+t.Name())
			})

			type tStruct struct {
				// only Name needs to be exported
				Name string

				value string
			}
			var tt = []tStruct{
				{Name: "cool", value: "data1"},
				{Name: "beans", value: "data2"},
			}

			convey.ConveyEachNow(t, tt, func(t *convey.Test, s tStruct) {
				order = append(order, "TABLE[value:"+s.value+"]:"+t.Name())
			})
		})

		t.That("else", func(t *convey.Test) {
			order = append(order, "ELSE:"+t.Name())
		})
	})

	convey.That("root2", t, func(t *convey.Test) {
		order = append(order, "ROOT2:"+t.Name())

		t.Convey("bonus suite", func(t *convey.Test) {
			order = append(order, "BONUS:"+t.Name())
		})
	})

	expect := []string{
		"ROOT:TestConvey/root",

		"ROOT:TestConvey/root/something",
		"SOMETHING:TestConvey/root/something",

		"ROOT:TestConvey/root/something/a",
		"SOMETHING:TestConvey/root/something/a",
		"TABLE:TestConvey/root/something/a",

		"ROOT:TestConvey/root/something/b",
		"SOMETHING:TestConvey/root/something/b",
		"TABLE:TestConvey/root/something/b",

		"ROOT:TestConvey/root/something/c",
		"SOMETHING:TestConvey/root/something/c",
		"TABLE:TestConvey/root/something/c",

		"ROOT:TestConvey/root/something/cool",
		"SOMETHING:TestConvey/root/something/cool",
		"TABLE[value:data1]:TestConvey/root/something/cool",

		"ROOT:TestConvey/root/something/beans",
		"SOMETHING:TestConvey/root/something/beans",
		"TABLE[value:data2]:TestConvey/root/something/beans",

		"ROOT:TestConvey/root/else",
		"ELSE:TestConvey/root/else",

		"ROOT2:TestConvey/root2",

		"ROOT2:TestConvey/root2/bonus_suite",
		"BONUS:TestConvey/root2/bonus_suite",
	}

	if msg := should.Resemble(order, expect); msg != "" {
		t.Error(msg)
	}
}
