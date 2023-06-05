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

import Link from '@mui/material/Link';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';

import {
  useAuthState,
  useGetAccessToken,
} from '@/common/components/auth_state_provider';
import {
  ExpandableEntry,
  ExpandableEntryBody,
  ExpandableEntryHeader,
} from '@/common/components/expandable_entry';
import { PropertyViewer } from '@/common/components/property_viewer';
import { PrpcClientExt } from '@/common/libs/prpc_client_ext';
import { getCodeSourceUrl } from '@/common/libs/url_utils';
import { extractProject } from '@/common/libs/utils';
import { StringPair } from '@/common/services/common';
import { MiloInternal, Project } from '@/common/services/milo_internal';
import {
  QueryTestMetadataRequest,
  ResultDb,
  TestMetadata,
} from '@/common/services/resultdb';
import { PropertyViewerConfig } from '@/common/store/user_config';

export interface TestIdLabelProps {
  readonly projectOrRealm: string; // A project name or a realm name.
  readonly testId: string;
}

const MAIN_GIT_REF = 'refs/heads/main';

function useProjectConfig(project: string) {
  const { identity } = useAuthState();
  const getAccessToken = useGetAccessToken();
  return useQuery({
    queryKey: [identity, MiloInternal.SERVICE, 'GetProjectCfg', { project }],
    queryFn: async () => {
      const miloInternalService = new MiloInternal(
        new PrpcClientExt(
          { host: '', insecure: location.protocol === 'http:' },
          getAccessToken
        )
      );
      const res = await miloInternalService.getProjectCfg(
        { project },
        { acceptCache: false, skipUpdate: true }
      );
      return res;
    },
  });
}

// TODO: query with pagination.
function useTestMetadata(req: QueryTestMetadataRequest) {
  const { identity } = useAuthState();
  const getAccessToken = useGetAccessToken();
  return useQuery({
    queryKey: [identity, ResultDb.SERVICE, 'QueryTestMetadata', req],
    queryFn: async () => {
      const resultDBService = new ResultDb(
        new PrpcClientExt({ host: CONFIGS.RESULT_DB.HOST }, getAccessToken)
      );
      const res = await resultDBService.queryTestMetadata(req, {
        acceptCache: false,
        skipUpdate: true,
      });
      if (!res.testMetadata || res.testMetadata.length === 0) {
        return {};
      }
      // Select the main branch. Fallback to the first element if main branch not found.
      const selected =
        res.testMetadata.find(
          (m) => m.sourceRef.gitiles?.ref === MAIN_GIT_REF
        ) || res.testMetadata[0];
      const testLocation = selected.testMetadata?.location;
      return {
        metadata: selected.testMetadata,
        sourceURL: testLocation
          ? getCodeSourceUrl(testLocation, selected.sourceRef.gitiles?.ref)
          : null,
      };
    },
  });
}

function propertiesToDisplay(
  projectCfg: Project,
  testMetadata?: TestMetadata
): StringPair[] {
  const propertiesCfgs = projectCfg.metadataConfig?.testMetadataProperties;
  // Return empty if no test metadata properties or, test metadata properties schema or display config is unspecified.
  if (
    !testMetadata?.properties ||
    !testMetadata?.properties_schema ||
    !propertiesCfgs
  ) {
    return [];
  }
  // Find the right display rules to apply to the test metadata properties based on the schema name.
  const propertiesCfg = propertiesCfgs.find(
    (t) => t.schema === testMetadata.properties_schema
  );
  if (!propertiesCfg) {
    return [];
  }
  const pairs: StringPair[] = [];
  for (const item of propertiesCfg.displayItems) {
    const value = extractProperty(testMetadata.properties, item.path);
    value && pairs.push({ key: item.displayName, value });
  }
  return pairs;
}

function extractProperty(
  properties: { [key: string]: unknown },
  path: string
): string | null {
  const pathTokens = path.split('.');
  let cur: any = properties;
  for (const token of pathTokens) {
    if (!cur) {
      return null;
    }
    cur = cur[token];
  }
  return typeof cur === 'string' ? cur : null;
}

export function TestIdLabel({ projectOrRealm, testId }: TestIdLabelProps) {
  const [extraMetadataExpanded, setExtraMetadataExpanded] = useState(false);
  const project = extractProject(projectOrRealm);
  const {
    data: testMetadata,
    isSuccess: tmIsSuccess,
    isLoading: tmIsLoading,
  } = useTestMetadata({ project, predicate: { testIds: [testId] } });

  const {
    data: projectCfg,
    isSuccess: cfgIsSuccess,
    isLoading: cfgIsLoading,
  } = useProjectConfig(project);
  return (
    <div
      css={{
        width: '100%',
        backgroundColor: 'var(--block-background-color)',
        padding: '6px 16px',
        fontFamily: "'Google Sans', 'Helvetica Neue', sans-serif",
        fontSize: '14px',
      }}
    >
      <table>
        <tbody>
          <tr>
            <td
              css={{
                color: 'var(--light-text-color)',
                /* Shrink the first column */
                width: '0px',
              }}
            >
              Project
            </td>
            <td>{project}</td>
          </tr>
          <tr>
            <td css={{ color: 'var(--light-text-color)' }}>ID</td>
            <td>{testId}</td>
          </tr>
          {!tmIsLoading && tmIsSuccess && (
            <>
              {testMetadata.metadata?.name && (
                <tr>
                  <td css={{ color: 'var(--light-text-color)' }}>Test</td>
                  {testMetadata.sourceURL ? (
                    <td>
                      <Link href={testMetadata.sourceURL} target="_blank">
                        {testMetadata.metadata.name}
                      </Link>
                    </td>
                  ) : (
                    <td>{testMetadata.metadata.name}</td>
                  )}
                </tr>
              )}
              {!cfgIsLoading &&
                cfgIsSuccess &&
                propertiesToDisplay(projectCfg, testMetadata.metadata).map(
                  (item, idx) => (
                    <tr key={idx}>
                      <td css={{ color: 'var(--light-text-color)' }}>
                        {item.key}
                      </td>
                      <td>{item.value}</td>
                    </tr>
                  )
                )}
            </>
          )}
        </tbody>
      </table>
      {!tmIsLoading && tmIsSuccess && testMetadata.metadata?.properties && (
        <ExpandableEntry expanded={extraMetadataExpanded}>
          <div css={{ color: 'var(--light-text-color)' }}>
            <ExpandableEntryHeader onToggle={setExtraMetadataExpanded}>
              Extra Metadata
            </ExpandableEntryHeader>
          </div>
          <ExpandableEntryBody ruler="none">
            <PropertyViewer
              properties={testMetadata.metadata.properties}
              config={PropertyViewerConfig.create({})}
            />
          </ExpandableEntryBody>
        </ExpandableEntry>
      )}
    </div>
  );
}
