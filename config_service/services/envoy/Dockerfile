# Copyright 2023 The LUCI Authors. All rights reserved.
# Use of this source code is governed under the Apache License, Version 2.0
# that can be found in the LICENSE file.
FROM envoyproxy/envoy:v1.26-latest

ENV PORT=8080

WORKDIR /app

COPY ./envoy.yaml .

# Validate the enovy configuration file.
# Note: It's a temporary solution in the developement stage, before we figure
# out a better way to validate them in CI/CD pipeline.
RUN envoy --mode validate -c ./envoy.yaml

EXPOSE 8080

ENTRYPOINT ["envoy", "-c", "./envoy.yaml"]