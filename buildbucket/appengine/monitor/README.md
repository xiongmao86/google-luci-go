# Buildbucket Monitor

Buildbucket Monitor is a micro-service that runs with a single Appengine
instance. Its job is to compute and report aggregated views of build stats
periodically.
e.g.,
- the maxmium pending time in a given Builder
- # of Builds per each staus in a given Builder

## Why does it run with a single Appengine instance?
It's to avoid unnecessary resets on the in-memory metric storage.
Once metric data is set, tsmon reports the last-seen data repeatedly
every single interval.

If multiple Appengine instances handles a task of computing aggregated
views, the following problem would occur.

(flush-interval := 1 min)
(hh:mm)
00:00, Ins-1 computed and reported the views for Builder A
00:01,
  - Ins-1 reported the views for Builder A, computed at the time of 00:00.
  - Ins-2 computed and reported the views for Builder A.
00:02,
  - Ins-1 reported the views for Builder A, computed at the time of 00:00
  - Ins-2 reported the views for Builder A, computed at the time of 00:01

In the above scenario, there is no way to determine which stream tells
the most fresh data.

This can be nicely handled in GKE, if a dedicated POD runs for the monitoring
work. That's what ResultDB's [global\_metrics] is for. In Buildbucket,
it was considered to spin up a GKE POD for the work, but a single Appengine
instance with basic scaling was chosen to avoid deployment complexity.

## How does it work
A cron request is sent to Monitor every minute. The cron handler computes
and reports aggregated views of all builders using manual flush().

[global\_metrics](https://source.chromium.org/chromium/infra/infra/+/master:go/src/go.chromium.org/luci/resultdb/internal/services/globalmetrics/metrics.go).
