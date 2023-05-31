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

import { useAuthState, useGetAccessToken } from '../../components/auth_state_provider';
import { PrpcClientExt } from '../../libs/prpc_client_ext';
import { getCodeSourceUrl } from '../../libs/url_utils';
import { extractProject } from '../../libs/utils';
import { StringPair } from '../../services/common';
import { MiloInternal, Project } from '../../services/milo_internal';
import { QueryTestMetadataRequest, ResultDb, TestMetadata } from '../../services/resultdb';
import { PropertyViewer } from '../../components/property_viewer';
import { PropertyViewerConfig } from '../../store/user_config';

const fakeProperties = {
  testCase: {
    id: {
      value: 'tauto.tast.cuj-shard-0',
    },
    '[()--+]meaning"': 'fsf',
    name: 'tast.cuj-shard-0',
    tags: [
      {
        value: 'suite:cuj',
      },
    ],
  },
  testCaseExec: {
    testHarness: {
      tauto: {},
    },
  },
  testCaseInfo: {
    owners: [
      {
        email: 'ChromeOS Performance Metrics Team (chromeos-perfmetrics-eng@google.com)',
      },
    ],
  },
};

const fakeSchema = 'fakeSchema';
const fakeMetadataConfig = {
  testMetadataProperties: [
    {
      schema: fakeSchema,
      displayItems: [{ displayName: 'testCaseID', path: 'testCase.id.value' }],
    },
  ]
}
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
        new PrpcClientExt({ host: '', insecure: location.protocol === 'http:' }, getAccessToken)
      );
      const res = await miloInternalService.getProjectCfg({ project }, { acceptCache: false, skipUpdate: true });
      return {
        metadataConfig: fakeMetadataConfig,
        ...res,
      } as Project;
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
      const resultDBService = new ResultDb(new PrpcClientExt({ host: CONFIGS.RESULT_DB.HOST }, getAccessToken));
      const res = await resultDBService.queryTestMetadata(req, { acceptCache: false, skipUpdate: true });
      if (!res.testMetadata) {
        return {};
      }
      // Select the main branch. Fallback to the first element if main branch not found.
      const selected = res.testMetadata.find((m) => m.sourceRef.gitiles?.ref === MAIN_GIT_REF) || res.testMetadata[0];
      const testLocation = selected.testMetadata?.location;
      if (selected.testMetadata === null) {
        return {};
      }
      return {
        metadata: {
          properties: fakeProperties,
          properties_schema: fakeSchema,
          ...selected.testMetadata,
        } as TestMetadata,
        sourceURL: testLocation ? getCodeSourceUrl(testLocation, selected.sourceRef.gitiles?.ref) : null,
      };
    },
  });
}

function propertiesToDisplay(projectCfg: Project, testMetadata?: TestMetadata) {
  const propertiesCfgs = projectCfg.metadataConfig?.testMetadataProperties;
  if (!testMetadata?.properties || !testMetadata?.properties_schema || !propertiesCfgs) {
    return;
  }
  const propertiesCfg = propertiesCfgs.find((t) => t.schema === testMetadata.properties_schema);
  if (!propertiesCfg) {
    return;
  }
  const pairs: StringPair[] = [];
  for (const item of propertiesCfg.displayItems) {
    pairs.push({ key: item.displayName, value: extractProperty(testMetadata.properties, item.path) });
  }
  return pairs;
}

function extractProperty(properties: { [key: string]: unknown }, path: string): string {
  const pathTokens = path.split('.');
  let cur: any = properties;
  for (const token of pathTokens) {
    cur = cur[token];
  }
  return cur;
}

export function TestIdLabel({ projectOrRealm, testId }: TestIdLabelProps) {
  const project = extractProject(projectOrRealm);
  const {
    data: testMetadata,
    isSuccess: mdIsSuccess,
    isLoading: mdIsLoading,
  } = useTestMetadata({ project, predicate: { testIds: [testId] } });

  const { data: projectCfg, isSuccess: cfgIsSuccess, isLoading: cfgIsLoading } = useProjectConfig(project);
  return (
    <>
    <table
      css={{
        width: '100%',
        backgroundColor: 'var(--block-background-color)',
        padding: '6px 16px',
        fontFamily: "'Google Sans', 'Helvetica Neue', sans-serif",
        fontSize: '14px',
      }}
    >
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
        {!mdIsLoading && mdIsSuccess && (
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
              propertiesToDisplay(projectCfg, testMetadata.metadata)?.map((item) => (
                <tr>
                  <td css={{ color: 'var(--light-text-color)' }}>{item.key}</td>
                  <td>{item.value}</td>
                </tr>
              ))}
          </>
        )}
      </tbody>
    </table>
    {!mdIsLoading && mdIsSuccess && (<PropertyViewer properties={testMetadata.metadata?.properties || {}} config={PropertyViewerConfig.create({})} />)}
    </>
  );
}
