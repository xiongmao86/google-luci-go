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

import { Grid } from '@mui/material';
import { useLayoutEffect } from 'react';

import { Artifact } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/artifact.pb';

import {
  useArtifactsLoading,
  useInvArtifacts,
  useResultArtifacts,
} from '../../context';

import './text_artifact';

interface Props {
  summaryHtml: string;
}

export function ResultSummary({ summaryHtml }: Props) {
  const artifactsLoading = useArtifactsLoading();
  const resultArtifacts = useResultArtifacts();
  const invArtifacts = useInvArtifacts();

  useLayoutEffect(() => {
    if (!artifactsLoading && resultArtifacts && invArtifacts) {
      const mappedArtifacts = new Map([
        ...resultArtifacts.map(
          (obj) => [obj.artifactId, obj] as [string, Artifact],
        ),
        ...invArtifacts.map(
          (obj) => ['inv-level/' + obj.artifactId, obj] as [string, Artifact],
        ),
      ]);
      window.dispatchEvent(
        new CustomEvent<Map<string, Artifact>>('artifactsReady', {
          detail: mappedArtifacts,
        }),
      );
    }
  }, [artifactsLoading, resultArtifacts, invArtifacts]);

  if (artifactsLoading) {
    return <></>;
  }

  return (
    <Grid
      sx={{
        maxHeight: '500px',
        overflow: 'auto',
      }}
      item
      // eslint-disable-next-line react/no-danger
      dangerouslySetInnerHTML={{
        __html: summaryHtml,
      }}
    ></Grid>
  );
}
