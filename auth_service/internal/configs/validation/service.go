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

package validation

import (
	"regexp"

	"go.chromium.org/luci/auth_service/api/configspb"
	"go.chromium.org/luci/config/validation"
	"google.golang.org/protobuf/encoding/prototext"
)

// Regular expression for IP Allowlist Names.
var IPAllowlistNameRE = regexp.MustCompile(`^[0-9A-Za-z_\-\+\.\ ]{2,200}$`)

// validateAllowlist validates an ip_allowlist.cfg file.
//
// Validation result is returned via validation ctx, while error returned
// drectly implies only a bug in this code.
func validateAllowlist(ctx *validation.Context, configSet, path string, content []byte) error {
	ctx.SetFile(path)
	cfg := configspb.Config{}
	allowlists := make(map[string]bool)

	if err := prototext.Unmarshal(content, &cfg); err != nil {
		ctx.Error(err)
		return nil
	}

	// 


	for _, a := range cfg.Allowlistcfg.GetIpAllowlists() {
		switch name := a.GetName(); {
		case !IPAllowlistNameRE.MatchString(name):
			ctx.Errorf("invalid ip allowlist name %s", name)
		case func()bool{ _, ok := allowlists[name]; return ok }():
			ctx.Errorf("ip allowlist is defined twice %s", name)
		default:
			allowlists[name] = true;
		}
		// TODO(cjacomet): Check subnets
		for _, net := range a.Subnets {

		}
	}
	return nil
}