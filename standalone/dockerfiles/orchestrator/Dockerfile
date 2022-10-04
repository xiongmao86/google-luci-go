#!/bin/bash

# Copyright 2022 The LUCI Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Intended to build a container that executes the orchestrator binary
# Expected to be built from standalone/ directory

ARG BASE_REGISTRY_URI=us-docker.pkg.dev/chromeos-partner-moblab/satlab-for-partners-base

###########################################################

FROM ${BASE_REGISTRY_URI}/alpine:latest

###########################################################

WORKDIR /

# Add external deps
RUN apk update && apk add \
    bash \
    git \
    wget

# Quick note- we initially fetch CIPD from depot tools git checkout
# However, we also include cipd in the spec file and that is the version that
# gets added to the PATH and will update itself

# Set up CIPD and run CIPD ensure.
RUN mkdir -p /cipd && chmod a+rx /cipd
RUN # increment this number to bypass the cache: 0
RUN git -C /root clone https://chromium.googlesource.com/chromium/tools/depot_tools.git
COPY dockerfiles/orchestrator/cipd/spec /cipd/spec
RUN /root/depot_tools/cipd ensure -ensure-file /cipd/spec -root /cipd -ensure-file-output /cipd/cipd_package_info.txt
# Add symlinks
RUN ln -s /cipd/orchestrator /usr/local/bin && ln -s /cipd/cipd /usr/local/bin 

CMD ["orchestrator"]