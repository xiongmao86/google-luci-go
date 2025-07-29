#!/bin/bash

set -euo pipefail

OUTPUT_DIR_IN_CONTAINER=/opt/out

git clone https://chromium.googlesource.com/chromium/tools/depot_tools.git /opt/depot_tools
export PATH="/opt/depot_tools:${PATH}"

# Prerequisites
apt update && apt install -y libfido2-dev

# Fetch
mkdir -p /opt/infra
( cd infra && fetch infra )

# Bootstrap vanilla infra go env
# Do this before patching CGO deps, otherwise bootstrap may fail.
infra/infra/go/bootstrap.py
eval "`infra/infra/go/env.py`"

# Patch
PATCH_REF=refs/changes/46/6780146/15
( cd infra/infra/go/src/go.chromium.org/luci && \
  git fetch https://chromium.googlesource.com/infra/luci/luci-go $PATCH_REF && git checkout FETCH_HEAD
)

# Build
export CGO_ENABLED=1
( cd infra/infra/go/src/go.chromium.org/luci && \
  go build -o ${OUTPUT_DIR_IN_CONTAINER}/luci-auth-fido2-plugin -x ./auth/client/cmd/luci-auth-fido2-plugin
)