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

import { ReactNode } from 'react';

import {
  Sources,
  TestVariant,
  TestVariantStatus,
} from '@/common/services/resultdb';

import { TestVerdictProvider } from '../context';

interface Props {
  readonly children: ReactNode;
  readonly testVariant?: TestVariant;
}

export function FakeTestVerdictContextProvider({ children }: Props) {
  const placeholderVerdict: TestVariant = {
    status: TestVariantStatus.UNEXPECTED,
    sourcesId: '123456',
    testId: 'test-123456',
    variantHash: 'hash-123456',
  };
  const placeholderSources: Sources = {};
  return (
    <TestVerdictProvider
      invocationID={'inv-123456'}
      testVerdict={placeholderVerdict}
      sources={placeholderSources}
    >
      {children}
    </TestVerdictProvider>
  );
}
