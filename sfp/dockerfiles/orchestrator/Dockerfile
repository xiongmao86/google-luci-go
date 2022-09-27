# Copyright 2022 The LUCI Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http:#www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Produces a container with the binary for the orchestrator
# Intended to be run from the top level of luci-go repository with the command
# docker build -t ochestrator:{tag} -f sfp/dockerfiles/orchestrator/Dockerfile .

ARG BASE_REGISTRY_URI=us-docker.pkg.dev/chromeos-partner-moblab/satlab-for-partners-base

###########################################################

FROM ${BASE_REGISTRY_URI}/golang:1.17.13-buster as builder

###########################################################

WORKDIR /go/src/app

# copy source code + any external go resources
COPY sfp/orchestrator ./
COPY go.mod .
COPY go.sum .

# execute go build
RUN make build

###########################################################

FROM ${BASE_REGISTRY_URI}/alpine:latest

###########################################################

COPY --from=builder /go/src/app/orchestrator /go/bin/orchestrator
ENV PATH="/go/bin:${PATH}"
CMD ["orchestrator"]
