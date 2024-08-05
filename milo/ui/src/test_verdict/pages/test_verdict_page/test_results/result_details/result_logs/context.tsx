// Copyright 2024 The LUCI Authors.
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

import { ReactNode, createContext, useEffect, useState } from 'react';
import { useUpdateEffect } from 'react-use';

import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import { Artifact } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/artifact.pb';

import { getSelectedResultIndex } from '../../utils';
import { useCombinedArtifacts } from '../context';

const SELECTED_ARTIFACT_URL_PARAM = 'selectedArtifact';

export interface ResultLogsContext {
  selectedArtifact: Artifact | null;
  updateSelectedArtifact: (artifact: Artifact | null) => void;
}

export const ResultLogsCtx = createContext<ResultLogsContext | null>(null);

interface ResultLogsProps {
  children: ReactNode;
}

export function ResultLogsProvider({ children }: ResultLogsProps) {
  const artifacts = useCombinedArtifacts();
  const [selectedArtifact, setSelectedArtifact] = useState<Artifact | null>(
    null,
  );

  const [urlSearchParams, setURLSearchParams] = useSyncedSearchParams();
  const selectedArtifactParam = urlSearchParams.get(
    SELECTED_ARTIFACT_URL_PARAM,
  );
  const selectedResultIndex = getSelectedResultIndex(urlSearchParams);

  useUpdateEffect(() => {
    updateSelectedArtifact(null);
  }, [selectedResultIndex]);

  useEffect(() => {
    if (selectedArtifactParam !== '' && artifacts.length !== 0) {
      if (
        selectedArtifact === null ||
        selectedArtifact.name !== selectedArtifactParam
      ) {
        setSelectedArtifact(
          artifacts.find(
            (artifact) => artifact.name === selectedArtifactParam,
          ) || null,
        );
      }
    }
  }, [selectedArtifactParam, artifacts, selectedArtifact]);

  function updateSelectedArtifact(artifact: Artifact | null) {
    if (artifact !== null) {
      setURLSearchParams(updateSelectedArtifactParam(artifact.name));
    } else {
      setURLSearchParams(updateSelectedArtifactParam(''));
    }
    setSelectedArtifact(artifact);
  }

  return (
    <ResultLogsCtx.Provider
      value={{
        selectedArtifact,
        updateSelectedArtifact,
      }}
    >
      {children}
    </ResultLogsCtx.Provider>
  );
}

function updateSelectedArtifactParam(artifactName: string) {
  return (params: URLSearchParams) => {
    const searchParams = new URLSearchParams(params);
    if (artifactName === '') {
      searchParams.delete(SELECTED_ARTIFACT_URL_PARAM);
    } else {
      searchParams.set(SELECTED_ARTIFACT_URL_PARAM, artifactName);
    }
    return searchParams;
  };
}
