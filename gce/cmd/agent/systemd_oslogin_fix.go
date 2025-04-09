// Copyright 2019 The LUCI Authors.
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

package main

import (
	"context"
	"os"
	"os/exec"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
)

// Ensure SystemdStrategy implements PlatformStrategy.
var _ PlatformStrategy = &SystemdOsloginFix{}

// SystemdStrategy is a Linux-specific PlatformStrategy using systemd.
// Implements PlatformStrategy.
type SystemdOsloginFix struct {
	LinuxStrategy
}

// systemdCfg is the path to write the Swarming bot systemd config.
const systemdCfg = "/etc/systemd/system/chrome-oslogin-fix.service"

// systemdTmpl is the name of the Swarming bot systemd config template asset.
const systemdTmpl = "chrome-oslogin-fix.service.tmpl"

// systemdSrv is the name of the Swarming bot systemd service.
const systemdSrv = "chrome-oslogin-fix"

// autostart configures the given Swarming bot code to be executed by the given
// python on startup for the given user, then starts the Swarming bot process.
// Implements PlatformStrategy.
func (*SystemdOsloginFix) autostart(c context.Context, path, user string, python string) error {
	subs := map[string]string{
		"User":    user,
	}
	s, err := substitute(c, string(GetAsset(systemdTmpl)), subs)
	if err != nil {
		return errors.Annotate(err, "failed to prepare template %q", systemdTmpl).Err()
	}

	logging.Infof(c, "installing: %s", systemdCfg)
	// 0644 allows the systemd config to be read by all users.
	// Useful when SSHing to the instance.
	if err := os.WriteFile(systemdCfg, []byte(s), 0644); err != nil {
		return errors.Annotate(err, "failed to write: %s", systemdCfg).Err()
	}

	// Enable the service so it starts on next boot.
	logging.Infof(c, "enabling %q", systemdSrv)
	if err := exec.Command("systemctl", "enable", systemdSrv).Run(); err != nil {
		return errors.Annotate(err, "failed to enable service %q", systemdSrv).Err()
	}

	// Start the service right now.
	logging.Infof(c, "starting %q", systemdSrv)
	if err := exec.Command("systemctl", "start", systemdSrv).Run(); err != nil {
		return errors.Annotate(err, "failed to start service %q", systemdSrv).Err()
	}
	return nil
}
