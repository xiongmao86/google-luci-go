package convey

import (
	"testing"
)

func TestUnstableSuiteNamesInner(t *testing.T) {
	externalState := ""
	getNextName := func() string {
		externalState += "a"
		return externalState
	}

	msgBuf := &messageBufferForTest{}

	topLevel("stable", t, func(t *Test) {
		t.ConveyNow("another", func(t *Test) {
			t.ConveyNow("unrelated", func(t *Test) {
			})
			t.ConveyNow(getNextName(), func(t *Test) {
				t.Fatal("we should never see this")
			})
			t.ConveyNow("extra", func(t *Test) {
			})
		})
	}, false, msgBuf)

	So(t, msgBuf.buf, should.HaveLength, 1)
	So(t, msgBuf.buf[0].methodName, shouldEqual[string], "Errorf")
	So(t, msgBuf.buf[0].message, shouldContainSubstring, `Failed to find "stable/another"/Convey("aa")`)
	So(t, msgBuf.buf[0].message, shouldContainSubstring, `found [unrelated aaa extra]`)
}

func TestUnstableSuiteNamesTopLevel(t *testing.T) {
	externalState := ""
	getNextName := func() string {
		externalState += "a"
		return externalState
	}

	msgBuf := &messageBufferForTest{}

	topLevel("stable", t, func(t *Test) {
		t.ConveyNow(getNextName(), func(t *Test) {
			t.Fatal("we should never see this")
		})
	}, false, msgBuf)

	So(t, msgBuf.buf, should.HaveLength, 1)
	So(t, msgBuf.buf[0].methodName, shouldResemble, "Errorf")
	So(t, msgBuf.buf[0].message, shouldContainSubstring, `Failed to find "stable"/Convey("a")`)
	So(t, msgBuf.buf[0].message, shouldContainSubstring, `found [aa]`)
}

func TestDuplicateSuiteNames(t *testing.T) {
	msgBuf := &messageBufferForTest{}

	topLevel("stable", t, func(t *Test) {
		t.ConveyNow("someTest", func(t *Test) {
		})
		t.ConveyNow("someTest", func(t *Test) {
		})
	}, false, msgBuf)

	So(t, msgBuf.buf, should.HaveLength, 2)
	So(t, msgBuf.buf[0].methodName, shouldResemble, "Fatalf")
	So(t, msgBuf.buf[0].message, shouldContainSubstring, `Found duplicate test suite`)
	So(t, msgBuf.buf[0].message, shouldContainSubstring, `someTest`)
	So(t, msgBuf.buf[1].methodName, shouldResemble, "FailNow")
}

func TestDoublePanic(t *testing.T) {
	msgBuf := &messageBufferForTest{absorbAllPanics: true}

	topLevel("top", t, func(t *Test) {
		defer func() {
			panic("something else")
		}()
		t.So(false, shouldResemble, true)
	}, false, msgBuf)

	So(t, msgBuf.buf, should.HaveLength, 2)
	So(t, msgBuf.buf[0].methodName, shouldResemble, "Fatal")
	So(t, msgBuf.buf[0].message, shouldContainSubstring, shouldResemble(false, true))
	So(t, msgBuf.buf[1].methodName, shouldResemble, "PANIC") // OK for this test; we are explicitly looking for this.

	So(t, msgBuf.absorbedPanics, should.Resemble, []any{"something else"})
}

func TestSo(t *testing.T) {
	msgBuf := &messageBufferForTest{absorbAllPanics: true}

	topLevel("top", t, func(t *Test) {
		t.So(true, shouldResemble, false)
	}, false, msgBuf)

	So(t, msgBuf.buf, should.HaveLength, 2)
	So(t, msgBuf.buf[0].methodName, shouldResemble, "Fatal")
	So(t, msgBuf.buf[0].message, shouldContainSubstring, shouldResemble(true, false))
	So(t, msgBuf.buf[1].methodName, shouldResemble, "FailNow")
}

func TestCheck(t *testing.T) {
	msgBuf := &messageBufferForTest{absorbAllPanics: true}

	topLevel("top", t, func(t *Test) {
		if t.Check(true, shouldResemble, false) {
			t.Fatal("Check returned true?")
		}
	}, false, msgBuf)

	So(t, msgBuf.buf, shouldHaveLength, 1)
	So(t, msgBuf.buf[0].methodName, shouldEqual[string], "Error")
	So(t, msgBuf.buf[0].message, shouldContainSubstring, shouldEqual(true, false).Message)
}
