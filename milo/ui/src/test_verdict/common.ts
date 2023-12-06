// Copyright 2023 The LUCI Authors.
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

import { ClusterResponse_ClusteredTestResult_ClusterEntry } from '@/proto/go.chromium.org/luci/analysis/proto/v1/clusters.pb';
import {
  TestResultBundle,
  TestVariant,
  TestVariantStatus,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';

export type DefinedTestVerdictStatus = Exclude<
  TestVariantStatus,
  TestVariantStatus.UNSPECIFIED | TestVariantStatus.UNEXPECTED_MASK
>;

export type QueriedTestResultBundle = NonNullableProps<
  TestResultBundle,
  'result'
>;

export type QueriedTestVerdict = NonNullableProps<TestVariant, 'variant'> & {
  status: DefinedTestVerdictStatus;
  results: readonly QueriedTestResultBundle[];
};

export type QueriedClusterEntry = NonNullableProps<
  ClusterResponse_ClusteredTestResult_ClusterEntry,
  'clusterId'
>;
