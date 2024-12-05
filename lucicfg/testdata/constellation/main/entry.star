load("#dep1//dep1.star", "dep1")
entry = dep1 + ".entry"

assert.eq(entry, "dep2.dep1.entry")