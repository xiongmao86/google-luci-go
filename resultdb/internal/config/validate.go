// Copyright 2022 The LUCI Authors.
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

package config

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	luciproto "go.chromium.org/luci/common/proto"
	"go.chromium.org/luci/config/validation"

	"go.chromium.org/luci/resultdb/pbutil"
	configpb "go.chromium.org/luci/resultdb/proto/config"
)

var (
	// https://source.chromium.org/chromium/infra/infra/+/main:luci/appengine/auth_service/proto/realms_config.proto;l=85;drc=04e290f764a293d642d287b0118e9880df4afb35
	realmRE = regexp.MustCompile(`^[a-z0-9_\.\-/]{1,400}$`)

	// https://cloud.google.com/storage/docs/bucket-naming (incomplete)
	GCSBucketRE = regexp.MustCompile(`^[a-z0-9_\.\-]{3,222}$`)
)

func validateStringConfig(ctx *validation.Context, name, cfg string, re *regexp.Regexp) {
	ctx.Enter(name)
	switch err := pbutil.ValidateWithRe(re, cfg); err {
	case pbutil.Unspecified:
		ctx.Errorf("empty %s is not allowed", name)
	case pbutil.DoesNotMatch:
		ctx.Errorf("invalid %s: %q", name, cfg)
	}
	ctx.Exit()
}

// Validates according to https://cloud.google.com/storage/docs/objects#naming
func validateGCSBucketPrefix(ctx *validation.Context, prefix string) {
	ctx.Enter(fmt.Sprintf("gcs_bucket_prefix: %s", prefix))
	defer ctx.Exit()

	prefixLen := len(prefix)
	if prefixLen < 1 || prefixLen > 1024 {
		ctx.Errorf("prefix: %q should have length between 1 and 1024", prefix)
	}
	if strings.HasPrefix(prefix, ".well-known/acme-challenge/") {
		ctx.Errorf("prefix: %q is not allowed", prefix)
	}
	if prefix == "." || prefix == ".." {
		ctx.Errorf("prefix: %q is not allowed, use '*' as wildcard to allow full access", prefix)
	}
	notAllowedChars, _ := strconv.Unquote(`"\u000a\u000b\u000c\u000d\u0085\u2028\u2029"`)
	if strings.ContainsAny(prefix, notAllowedChars) {
		ctx.Errorf("prefix: %q contains carriage return or line feed characters, which is not allowed", prefix)
	}
}

func validateRealmGcsAllowlist(ctx *validation.Context, allowList *configpb.RealmGcsAllowList) {
	ctx.Enter(fmt.Sprintf("GCS allow list for realm: %s", allowList.Realm))
	defer ctx.Exit()

	validateStringConfig(ctx, "realm_name", allowList.Realm, realmRE)
	for _, prefixes := range allowList.GcsBucketPrefixes {
		validateStringConfig(ctx, "gcs_bucket_name", prefixes.Bucket, GCSBucketRE)
		for _, prefix := range prefixes.AllowedPrefixes {
			validateGCSBucketPrefix(ctx, prefix)
		}
	}
}

// validateProjectConfigRaw deserializes the project-level config message
// and passes it through the validator.
func validateProjectConfigRaw(ctx *validation.Context, content string) *configpb.ProjectConfig {
	msg := &configpb.ProjectConfig{}
	if err := luciproto.UnmarshalTextML(content, msg); err != nil {
		ctx.Errorf("failed to unmarshal as text proto: %s", err)
		return nil
	}
	validateProjectConfig(ctx, msg)
	return msg
}

func validateProjectConfig(ctx *validation.Context, cfg *configpb.ProjectConfig) {
	for _, allowList := range cfg.RealmGcsAllowlist {
		validateRealmGcsAllowlist(ctx, allowList)
	}
}
