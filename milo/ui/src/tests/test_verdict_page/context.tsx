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

import {
  Dispatch,
  ReactNode,
  SetStateAction,
  createContext,
  useContext,
  useState,
} from 'react';

import { Sources, TestVariant } from '@/common/services/resultdb';

interface TestVariantContext {
  invocationID: string;
  testVariant: TestVariant;
  setTestVariant: Dispatch<SetStateAction<TestVariant>>;
  project: string;
  selectedResult: number;
  setSelectedResult: Dispatch<SetStateAction<number>>;
  sources: Sources;
}

const testVariantCtx = createContext<TestVariantContext | null>(null);

export interface TestVariantContextProviderProps {
  readonly children: ReactNode;
  readonly invocationID: string;
  readonly variant: TestVariant;
  readonly project: string;
  readonly sources: Sources;
}

export function TestVariantContextProvider({
  children,
  invocationID,
  variant,
  project,
  sources,
}: TestVariantContextProviderProps) {
  const [testVariant, setTestVariant] = useState(variant);
  const [selectedResult, setSelectedResult] = useState(0);
  return (
    <testVariantCtx.Provider
      value={{
        invocationID,
        testVariant,
        setTestVariant,
        project,
        selectedResult,
        setSelectedResult,
        sources,
      }}
    >
      {children}
    </testVariantCtx.Provider>
  );
}

export function useInvocationID() {
  const context = useContext(testVariantCtx);
  if (!context) {
    throw Error('useInvocationID can only be used in a TestVariantContext.');
  }
  return context.invocationID;
}

export function useTestVariant() {
  const context = useContext(testVariantCtx);
  if (!context) {
    throw Error('useTestVariant can only be used in a TestVariantContext.');
  }
  return context.testVariant;
}

export function useSetTestVariant() {
  const context = useContext(testVariantCtx);
  if (!context) {
    throw Error('useTestVariant can only be used in a TestVariantContext.');
  }
  return context.setTestVariant;
}

export function useProject() {
  const context = useContext(testVariantCtx);
  if (!context) {
    throw Error('useProject can only be used in a TestVariantContext.');
  }
  return context.project;
}

export function useSelectedResult() {
  const context = useContext(testVariantCtx);
  if (!context) {
    throw Error('useSelectedResult can only be used in a TestVariantContext.');
  }
  return context.selectedResult;
}

export function useSetSelectedResult() {
  const context = useContext(testVariantCtx);
  if (!context) {
    throw Error(
      'useSetSelectedResult can only be used in a TestVariantContext.',
    );
  }
  return context.setSelectedResult;
}

export function useSources() {
  const context = useContext(testVariantCtx);
  if (!context) {
    throw Error('useSources can only be used in a TestVariantContext.');
  }
  return context.sources;
}
