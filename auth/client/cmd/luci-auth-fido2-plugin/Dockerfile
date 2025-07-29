FROM debian:latest

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y \
    build-essential \
    curl \
    git \
    python3 \
    ca-certificates \
    bash

RUN mkdir -p /opt/out
WORKDIR /opt
COPY "linux_build.sh" "/opt/"

# Mount outputdir to /opt/out
ENTRYPOINT ["/opt/linux_build.sh"]
