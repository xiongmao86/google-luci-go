// Copyright 2025 The LUCI Authors.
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

package model

import (
	"testing"
	"time"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func TestStringPairsSerializer(t *testing.T) {
	t.Parallel()
	testTime := time.Date(2025, time.January, 1, 2, 3, 4, 0, time.UTC)
	slice := createTaskSlice("a", testTime, testTime.Add(10*time.Minute), "pool", "botID")
	t.Run("serialize_properties", func(t *testing.T) {
		s := &stringPairsSerializer{}
		s.writeTaskProperties(slice.Properties)
		expected := []StringPair{
			{Key: "idempotent", Value: "true"},
			{Key: "relativeCwd", Value: "./rel/cwd"},
			{Key: "execution_timeout_secs", Value: "123"},
			{Key: "grace_period_secs", Value: "456"},
			{Key: "io_timeout_secs", Value: "789"},
			{Key: "command.0", Value: "run"},
			{Key: "command.1", Value: "a"},
			{Key: "outputs.0", Value: "o1"},
			{Key: "outputs.1", Value: "o2"},
			{Key: "env.k1", Value: "v1"},
			{Key: "env.k2", Value: "a"},
			{Key: "env_prefixes.p1.0", Value: "v1"},
			{Key: "env_prefixes.p1.1", Value: "v2"},
			{Key: "env_prefixes.p2.0", Value: "a"},
			{Key: "dimensions.d1.0", Value: "v1"},
			{Key: "dimensions.d1.1", Value: "v2"},
			{Key: "dimensions.d2.0", Value: "a"},
			{Key: "dimensions.id.0", Value: "botID"},
			{Key: "dimensions.pool.0", Value: "pool"},
			{Key: "caches.0.Name", Value: "n1"},
			{Key: "caches.0.Path", Value: "p1"},
			{Key: "caches.1.Name", Value: "n2"},
			{Key: "caches.1.Path", Value: "p2"},
			{Key: "cas_input_root.cas_instance", Value: "cas-inst"},
			{Key: "cas_input_root.digest.hash", Value: "cas-hash"},
			{Key: "cas_input_root.digest.size_bytes", Value: "1234"},
			{Key: "cipd_input.server", Value: "server"},
			{Key: "cipd_input.client_package.package_name", Value: "client-package"},
			{Key: "cipd_input.client_package.version", Value: "client-version"},
			{Key: "cipd_input.client_package.path", Value: ""},
			{Key: "cipd_input.packages.0.package_name", Value: "pkg1"},
			{Key: "cipd_input.packages.0.version", Value: "ver1"},
			{Key: "cipd_input.packages.0.path", Value: "path1"},
			{Key: "cipd_input.packages.1.package_name", Value: "pkg2"},
			{Key: "cipd_input.packages.1.version", Value: "ver2"},
			{Key: "cipd_input.packages.1.path", Value: "path2"},
			{Key: "containment.containment_type", Value: "123"},
			{Key: "containment.lower_priority", Value: "true"},
			{Key: "containment.limit_processes", Value: "456"},
			{Key: "containment.limit_total_committed_memory", Value: "789"},
		}
		assert.That(t, s.pairs, should.Match(expected))
	})

}
