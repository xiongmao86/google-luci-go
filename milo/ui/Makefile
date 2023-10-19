default: help

help:
	@echo "Available commands:"
	@sed -n '/^[a-zA-Z0-9_]*:/s/:.*//p' <Makefile

node_deps:
	npm ci

build: node_deps
	npm run build

# Used when building release tarballs. See
# https://chromium.googlesource.com/infra/luci/luci-go/+/refs/heads/main/build/gae/milo.yaml#8
release:
	npm ci && npm run build

test: node_deps
	npm run test

lint: node_deps
	npx eslint ./src

format: node_deps
	npx eslint ./src --fix

# Use ts-proto instead of the official grpc-web because it is RPC framework
# agnostic. This is curcial because we use a non-standard protocol (pRPC) for
# client-server communication.
gen_proto:
	rm -rf ./src/proto && \
	mkdir ./src/proto && \
	cd ../../../../ && \
	protoc \
	  --plugin=./go.chromium.org/luci/milo/ui/node_modules/.bin/protoc-gen-ts_proto \
		-I=./go.chromium.org/luci/common/proto/googleapis \
		-I=./ \
		--ts_proto_out=./go.chromium.org/luci/milo/ui/src/proto \
		\
		`# Add '.pb' so it can be ignored by presubmit upload checks.` \
		--ts_proto_opt=fileSuffix=.pb \
		\
		--ts_proto_opt=forceLong=string,esModuleInterop=true, \
		--ts_proto_opt=removeEnumPrefix=true,unrecognizedEnum=false \
		--ts_proto_opt=useDate=string,useReadonlyTypes=true \
		\
		./go.chromium.org/luci/analysis/proto/v1/clusters.proto \
		./go.chromium.org/luci/analysis/proto/v1/test_history.proto \
		./go.chromium.org/luci/bisection/proto/v1/analyses.proto \
		./go.chromium.org/luci/buildbucket/proto/builder_service.proto \
		./go.chromium.org/luci/buildbucket/proto/builds_service.proto \
		./go.chromium.org/luci/milo/proto/v1/rpc.proto \
		./go.chromium.org/luci/resultdb/proto/v1/resultdb.proto \
		./go.chromium.org/luci/swarming/proto/api_v2/swarming.proto \
