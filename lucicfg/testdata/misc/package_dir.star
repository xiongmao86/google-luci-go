# In tests, the repo root is set to be lucicfg directory and the main package
# root is set to be lucicfg/testdata (see starlark_test.go).

def test_package_dir():
    rel, ok = __native__.package_dir(".")
    assert.true(ok)
    assert.eq(rel, ".")

    rel, ok = __native__.package_dir("generated")
    assert.true(ok)
    assert.eq(rel, "..")

    rel, ok = __native__.package_dir("generated/deeper")
    assert.true(ok)
    assert.eq(rel, "../..")

    rel, ok = __native__.package_dir("../generated")
    assert.true(ok)
    assert.eq(rel, "../testdata")

    rel, ok = __native__.package_dir("../generated/deeper")
    assert.true(ok)
    assert.eq(rel, "../../testdata")

    # Outside of the repo root.
    rel, ok = __native__.package_dir("../../generated")
    assert.true(not ok)
    assert.eq(rel, "")

test_package_dir()
