#!/usr/bin/env bash

SCRIPT_DIR=$( cd -- "$( dirname -- "${BASH_SOURCE[0]}" )" &> /dev/null && pwd )
cd ${SCRIPT_DIR}

function update {
  cd $1

  mv go.mod.template go.mod
  mv go.sum.template go.sum

  go get -tool $2
  go mod tidy

  mv go.mod go.mod.template
  mv go.sum go.sum.template

  cd ..
}

update modern google.golang.org/protobuf/cmd/protoc-gen-go@latest
update ancient github.com/golang/protobuf/protoc-gen-go@latest
