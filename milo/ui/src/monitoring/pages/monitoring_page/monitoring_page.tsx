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

import { CircularProgress } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { Link, useParams } from 'react-router-dom';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { usePrpcQuery } from '@/common/hooks/prpc_query';
import { Alerts } from '@/monitoring/components/alerts';
import {
  AlertJson,
  AnnotationJson,
  TreeJson,
  bugFromJson,
} from '@/monitoring/util/server_json';
import {
  AlertsClientImpl,
  ListAlertsRequest,
} from '@/proto/infra/appengine/sheriff-o-matic/proto/v1/alerts.pb';

// The configured trees that can be monitored.
// TODO: Ideally remove all of this configuration, or at least move it into LUCI config.
const trees: TreeJson[] = [
  {
    name: 'android',
    display_name: 'Android',
    bug_queue_label: 'sheriff-android',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'angle',
    display_name: 'Angle',
    default_monorail_project_name: 'angleproject',
  },
  {
    name: 'chrome_browser_release',
    display_name: 'Chrome Browser Release',
    bug_queue_label: 'sheriff-chrome-release',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'chromeos',
    display_name: 'Chrome OS',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'chromium',
    display_name: 'Chromium',
    bug_queue_label: 'sheriff-chromium',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'chromium.clang',
    display_name: 'Chromium Clang',
    default_monorail_project_name: 'chromium',
  },
  { name: 'chromium.fuzz', display_name: 'Chromium Fuzz' },
  {
    name: 'chromium.gpu',
    display_name: 'Chromium GPU',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'chromium.perf',
    display_name: 'Chromium Perf',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'dawn',
    display_name: 'Dawn',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'fuchsia',
    display_name: 'Fuchsia',
    bug_queue_label: 'sheriff-fuchsia',
    default_monorail_project_name: 'fuchsia',
  },
  {
    name: 'ios',
    display_name: 'iOS',
    default_monorail_project_name: 'chromium',
  },
  {
    name: 'lacros_skylab',
    display_name: 'Lacros Skylab',
    default_monorail_project_name: 'chromium',
  },
];

export const MonitoringPage = () => {
  const { tree: treeName } = useParams();
  const tree = trees.filter((t) => t.name == treeName)?.[0];

  const alerts = usePrpcQuery({
    host: SETTINGS.sheriffOMatic.host,
    ClientImpl: AlertsClientImpl,
    method: 'ListAlerts',
    request: ListAlertsRequest.fromPartial({
      parent: `trees/${treeName}`,
    }),
    options: {
      refetchInterval: 60000,
      enabled: !!(treeName && tree),
    },
  });
  // TODO: This doesn't work - replace with RPC when available.
  const { data: annotations } = useQuery({
    queryKey: ['annotations', treeName],
    queryFn: async () => {
      const response = await fetch(`api/v1/annotations/${treeName}`);
      if (!response.ok) {
        throw new Error(response.statusText);
      }
      const json: AnnotationJson[] = await response.json();
      const annotations: { [key: string]: AnnotationJson } = {};
      json.forEach((annotation) => {
        annotations[annotation.key] = annotation;
      });
      return annotations;
    },
    refetchInterval: 60000,
    enabled: !!(treeName && tree),
  });
  if (!treeName || !tree) {
    return (
      <>
        <p>Please choose a tree to monitor:</p>
        <ul>
          {trees.map((t) => (
            <li key={t.name}>
              <Link to={`/ui/labs/monitoring/${t.name}`}>{t.name}</Link>
            </li>
          ))}
        </ul>
      </>
    );
  }
  // TODO: Get bugs from Buganizer.  Must be sorted by priority.
  const bugQueue = { issues: [], extras: { priority_field: '' } };
  const bugs = bugQueue.issues.map((i) =>
    bugFromJson(i, bugQueue.extras.priority_field),
  );

  if (alerts.isLoading) {
    return <CircularProgress />;
  }
  if (alerts.isError) {
    throw alerts.error;
  }
  return (
    <Alerts
      alerts={alerts.data.alerts.map(
        (a) => JSON.parse(a.alertJson) as AlertJson,
      )}
      tree={tree}
      bugs={bugs}
      annotations={annotations || {}}
    />
  );
};

export const element = (
  // See the documentation for `<LoginPage />` for why we handle error this way.
  <RecoverableErrorBoundary key="monitoring-page">
    <MonitoringPage />
  </RecoverableErrorBoundary>
);
