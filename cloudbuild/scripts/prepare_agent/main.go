// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package main

import (
	"context"
	"fmt"
	"os"

	"google.golang.org/protobuf/encoding/protojson"

	bbpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/errors"
)

// This script reads secrets from env variables and writes them to
// /workplace/BuildbucketAgentContext.json so that CloudBuild can use it when
// calling bbagent.
func mainImp(ctx context.Context) error {
	bbAgentContext := &bbpb.BuildbucketAgentContext{
		TaskId: os.Getenv("BUILD_ID"),
		Secrets: &bbpb.BuildSecrets{
			StartBuildToken:               os.Getenv("START_BUILD_TOKEN"),
			ResultdbInvocationUpdateToken: os.Getenv("RESULTDB_INVOCATION_UPDATE_TOKEN"),
		},
	}
	// Write the file
	f, err := os.Create("/workspace/BuildbucketAgentContext.json")
	if err != nil {
		return errors.Annotate(err, "could not create context file").Err()
	}
	defer f.Close()
	payload, err := protojson.Marshal(bbAgentContext)
	if err != nil {
		return errors.Annotate(err, "could not marshal proto").Err()
	}
	_, err = f.Write(payload)
	return errors.Annotate(err, "could write to context file").Err()
}

func main() {
	if err := mainImp(context.Background()); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
