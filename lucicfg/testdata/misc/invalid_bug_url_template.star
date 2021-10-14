luci.project(
    name = "infra",
    milo = "luci-milo.appspot.com",
)

luci.milo(
    bug_url_template = "https://unsupported.domain.com",
)

# Expect errors:
#
# Traceback (most recent call last):
#   //testdata/misc/invalid_bug_url_template.star: in <toplevel>
#   <builtin>: in _milo
#   @stdlib//internal/validate.star: in _string
#   <builtin>: in fail
# Error: bad "bug_url_template": "https://unsupported.domain.com" should match "^https://(bugs\\.chromium\\.org|(b|buganizer)\\.corp\\.google\\.com)(/.*)?$"
