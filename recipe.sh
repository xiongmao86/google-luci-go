#!/bin/sh
set -eux

cd $(dirname $0)

cipd install infra/recipe_bundles/chromium.googlesource.com/infra/luci/recipes-py refs/heads/main -root kitchen-checkout/

builddef=$(cat json.json | led launch -dump | jq -r '.task_slices[0].properties.command[3]')

go run go.chromium.org/luci/auth/client/cmd/luci-auth \
   context -expose-system-account -verbose \
   -token-server-host luci-token-server-dev.appspot.com \
   -act-as-service-account chromium-ci-builder-dev@chops-service-accounts.iam.gserviceaccount.com -- \
   go run go.chromium.org/luci/buildbucket/cmd/bbagent -logtostderr -output result.json $builddef

echo https://luci-milo-dev.appspot.com/raw/build/luci-logdog-dev.appspot.com/chromium/$(jq -r .infra.logdog.prefix result.json)/+/build.proto
