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


# This file is used to upload the containers in our base containers repo found at
# https:#pantheon.corp.google.com/artifacts/docker/chromeos-partner-moblab/us/satlab-for-partners-base?project=chromeos-partner-moblab
set -x
set -e

BUILD_CONTAINER_REGISTRY=us-docker.pkg.dev/chromeos-partner-moblab/satlab-for-partners-base

CONTAINERS=(
    alpine:latest
    golang:1.17.13-buster
)

for container in ${CONTAINERS[@]}
do
    docker pull "${container}"
    docker tag "${container}" "${BUILD_CONTAINER_REGISTRY}/${container}"
    docker push "${BUILD_CONTAINER_REGISTRY}/${container}"
done
