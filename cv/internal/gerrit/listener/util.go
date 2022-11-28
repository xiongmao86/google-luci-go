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

package listener

import (
	"context"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/retry/transient"

	"go.chromium.org/luci/cv/internal/configs/srvcfg"
)

// IsPubsubEnabled returns whether listener is configured to process pubsub
// messages for a given project.
//
// The returned value only tells the intention, based on the config.
// It's possible that listener
// - is still processing pubsub messages even if this function returns false
// - stopped processing pubsub messages even if this function returns true
func IsPubsubEnabled(ctx context.Context, prj string) (bool, error) {
	cfg, err := srvcfg.GetListenerConfig(ctx)
	if err != nil {
		return false, transient.Tag.Apply(err)
	}
	chk, err := MakeListenerProjectChecker(ctx, cfg)
	if err != nil {
		return false, errors.Annotate(err, "MakeListenerProjectChecker").Err()
	}
	return chk(prj)
}
