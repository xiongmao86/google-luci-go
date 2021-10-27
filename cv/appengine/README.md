# The LUCI CV entry point as a GAE Service.

## Local development.

To run CV locally, basically do:

    go build
    ./appengine

then read its output and click emitted links :)

### To test with some data, you can connect to -dev project.

It's useful to con

./appengine
This will start listening on dwendpoints.
The LUCI Change Verifier service will be responsible for running
verifications on and submitting CLs that are under review.

TODO(crbug.com/920494): This is unfinished; the docs should
be updated when more of the service is implemented.
See go/luci-cv-design and go/luci-cv-arch-gae for design plans.
