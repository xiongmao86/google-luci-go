// Copyright 2021 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tryjob

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/ioutil"

	"github.com/gomodule/redigo/redis"
	v1 "go.chromium.org/luci/common/api/buildbucket/buildbucket/v1"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/redisconn"
	"go.chromium.org/luci/server/router"
)

// HTTP 204 - No Content.
const noContent = 204

// Prefix external ids with this to generate redis keys.
const tryjobRedisPrefix = "Tryjob"

// InstallHandlers installs tryjob pubsub handler.
func InstallHandlers(srv *server.Server) {
	m := router.NewMiddlewareChain(
		auth.Authenticate(srv.CookieAuth),
	)
	srv.Routes.POST("/pubsub/tryjobs", m, handlePubsubPush)
}

func handlePubsubPush(c *router.Context) {
	// PubSub will not retry the message if we return this error code.
	httpCode := noContent
	defer c.Writer.WriteHeader(httpCode)

	reqBody, err := c.Request.GetBody()
	if err != nil {
		logging.Errorf(c.Context, "Error while handling pubsub push: %s", err)
		return
	}
	bodyBytes, err := ioutil.ReadAll(reqBody)
	if err != nil {
		logging.Errorf(c.Context, "Error while reading pubsub push: %s", err)
		return
	}
	message := &pubSubMessage{}
	if err := json.Unmarshal(bodyBytes, message); err != nil {
		logging.Errorf(c.Context, "Error while unmarshalling pubsub push body: %s", err)
		return
	}

	buildJson, err := base64.StdEncoding.DecodeString(message.Message.Data)
	if err != nil {
		logging.Errorf(c.Context, "Error while decoding pubsub push payload: %s", err)
		return
	}
	build := &buildMessage{}
	if err := json.Unmarshal(buildJson, build); err != nil {
		logging.Errorf(c.Context, "Error while unmarshalling build message: %s", err)
		return
	}
	switch isRelevant, err := checkRelevant(c.Context, build.Build.Id); {
	case err != nil:
		logging.Errorf(c.Context, "Error checking for build on redis: %s", err)
		return
	case isRelevant:
		logging.Debugf(c.Context, "Received from %s a notification that tryjob %d is in status %s", build.Hostname, build.Build.Id, build.Build.Status, build.Build.Result)
	}
}

func checkRelevant(ctx context.Context, ExternalID int64) (bool, error) {
	conn, err := redisconn.Get(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	ret, err := redis.Bool(conn.Do("GET", tryjobRedisKey(ExternalID)))
	if err == redis.ErrNil {
		return false, nil
	}
	return ret, err
}

func tryjobRedisKey(p int64) string {
	return fmt.Sprintf("%s:%d", tryjobRedisPrefix, p)
}

type pubSubMessage struct {
	Message struct {
		MessageID  string            `json:"messageId"`
		Data       string            `json:"data"`
		Attributes map[string]string `json:"attributes"`
	} `json:"message"`
}

type buildMessage struct {
	Build    *v1.LegacyApiCommonBuildMessage
	Hostname string `json:"hostname"`
}
