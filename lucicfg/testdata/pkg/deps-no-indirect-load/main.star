exec("@lucicfg/dep1//dep.star") # works
exec("@lucicfg/dep2//dep.star") # fails

# Expect errors:
#
#
# Traceback (most recent call last):
#   //main.star: in <toplevel>
# Error in exec: cannot exec @lucicfg/dep2//dep.star: lucicfg/tests doesn't depend on lucicfg/dep2 in its PACKAGE.star
