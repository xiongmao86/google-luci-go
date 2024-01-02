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

import BugReportIcon from '@mui/icons-material/BugReport';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import SearchIcon from '@mui/icons-material/Search';
import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Chip,
  CircularProgress,
  IconButton,
  InputAdornment,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import { usePrpcQuery } from '@/common/hooks/prpc_query';
import {
  AlertJson,
  AnnotationJson,
  TreeJson,
  BugId,
  Bug,
  bugFromJson,
  bugFromId,
} from '@/monitoring/util/server_json';
import {
  AlertsClientImpl,
  ListAlertsRequest,
} from '@/proto/infra/appengine/sheriff-o-matic/proto/v1/alerts.pb';

import { AlertTable } from '../../components/alert_table';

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

interface CategorizedAlerts {
  // Alerts not associated with a bug that have occurred in more than one consecutive build.
  consistentFailures: AlertJson[];
  // Alerts not associated with bugs that have only happened once.
  newFailures: AlertJson[];
  // All the alerts assoctiated with each bug.
  bugAlerts: { [bug: string]: AlertJson[] };
  // All the bugs associated with each alert.
  alertBugs: { [alertKey: string]: BugId[] };
}

// Sort alerts into categories - one for each bug, and the leftovers into
// either consistent (multiple failures) or new (a single failure).
const categorizeAlerts = (
  alerts: AlertJson[],
  annotations: { [key: string]: AnnotationJson },
): CategorizedAlerts => {
  const categories: CategorizedAlerts = {
    consistentFailures: [],
    newFailures: [],
    bugAlerts: {},
    alertBugs: {},
  };
  if (annotations) {
    for (const alert of alerts) {
      const annotation = annotations[alert.key];
      for (const b of annotation?.bugs || []) {
        categories.bugAlerts[b.id] = categories.bugAlerts[b.id] || [];
        categories.bugAlerts[b.id].push(alert);
        categories.alertBugs[alert.key] = categories.alertBugs[alert.key] || [];
        categories.alertBugs[alert.key].push(b);
      }
    }
  }
  for (const alert of alerts) {
    if (categories.alertBugs[alert.key]) {
      continue;
    }
    const builder = alert.extension?.builders?.[0];
    const failureCount =
      builder && builder.first_failure_build_number == 0
        ? undefined
        : builder.latest_failure_build_number -
          builder.first_failure_build_number +
          1;
    const isNewFailure = failureCount === 1;
    if (isNewFailure) {
      categories.newFailures.push(alert);
    } else {
      categories.consistentFailures.push(alert);
    }
  }
  return categories;
};

interface AlertGroupProps {
  tree: TreeJson;
  alerts: AlertJson[];
  groupName: string;
  groupDescription: string;
  defaultExpanded: boolean;
  bugs: Bug[];
  alertBugs: { [alertKey: string]: BugId[] };
}
// A collapsible group of alerts like 'consistent failures' or 'new failures'.
// Similar to BugGroup, but is never associated with a bug.
export const AlertGroup = ({
  tree,
  alerts,
  groupName,
  groupDescription,
  defaultExpanded,
  bugs,
  alertBugs,
}: AlertGroupProps) => {
  return (
    <Accordion defaultExpanded={defaultExpanded}>
      <AccordionSummary expandIcon={<ExpandMoreIcon />}>
        <Typography>
          <Tooltip
            title={`There are ${
              alerts ? alerts.length : 0
            } ${groupName} not linked to any bugs`}
          >
            <Chip
              sx={{ marginRight: '8px' }}
              label={alerts ? alerts.length : 0}
              variant="outlined"
              color={alerts && alerts.length > 0 ? 'primary' : undefined}
            />
          </Tooltip>{' '}
          {groupName}{' '}
          <small style={{ opacity: '50%' }}>{groupDescription}</small>
        </Typography>
      </AccordionSummary>
      <AccordionDetails>
        {alerts.length > 1 ? (
          <AlertTable
            alertBugs={alertBugs}
            alerts={alerts}
            tree={tree}
            bugs={bugs}
          />
        ) : (
          <Typography sx={{ opacity: '50%' }}>
            No alerts are currently in the {groupName} group.
          </Typography>
        )}
      </AccordionDetails>
    </Accordion>
  );
};

// filterAlerts returns the alerts that match the given filter string typed by the user.
// alerts can match in step name, builder name, test id, or whatever else is useful to users.
const filterAlerts = (alerts: AlertJson[], filter: string): AlertJson[] => {
  if (filter === '') {
    return alerts;
  }
  const re = new RegExp(filter);
  return alerts.filter((alert) => {
    if (
      alert.extension.builders.filter(
        (b) => re.test(b.bucket) || re.test(b.builder_group) || re.test(b.name),
      ).length > 0
    ) {
      return true;
    }
    if (
      alert.extension.reason?.tests?.filter(
        (t) => re.test(t.test_id) || re.test(t.test_id),
      ).length > 0
    ) {
      return true;
    }
    return re.test(alert.title) || re.test(alert.extension.reason?.step);
  });
};

interface BugGroupProps {
  bug: Bug;
  alerts: AlertJson[];
  tree: TreeJson;
  bugs: Bug[];
  alertBugs: { [alertKey: string]: BugId[] };
}
// A collapsible group of failures that are associated with a bug.
// Similar to AlertGroup, but displays bug information as well.
const BugGroup = ({ bug, alerts, tree, bugs, alertBugs }: BugGroupProps) => {
  return (
    <>
      <Accordion defaultExpanded={false}>
        <AccordionSummary expandIcon={<ExpandMoreIcon />}>
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              width: '100%',
            }}
          >
            <Typography sx={{ flexShrink: '1' }}>
              <Tooltip
                title={`There are ${
                  alerts ? alerts.length : 0
                } alerts linked to this bug`}
              >
                <Chip
                  sx={{ marginRight: '8px' }}
                  label={alerts ? alerts.length : 0}
                  variant="outlined"
                  color={alerts && alerts.length > 0 ? 'primary' : undefined}
                />
              </Tooltip>
              {/* TODO: copy button because can't highlight the text here. */}{' '}
              <a href={bug.link} style={{ textDecoration: 'none' }}>
                crbug.com/{bug.number}
              </a>{' '}
              {bug.summary !== undefined ? (
                bug.summary
              ) : (
                <span style={{ opacity: '50%' }}>
                  Unable to read bug information, please add the &quot;
                  {tree.bug_queue_label}&quot; label to the bug.
                </span>
              )}{' '}
              {bug.labels.map((l) => (
                <small key={l} style={{ opacity: '50%' }}>
                  {' '}
                  {l}{' '}
                </small>
              ))}
            </Typography>
            <Typography sx={{ flexShrink: '0' }}>
              {bug.status !== undefined ? (
                <Chip label={<small>{bug.status}</small>} variant="outlined" />
              ) : null}
              {bug.priority !== undefined ? (
                <Chip
                  sx={{ marginLeft: '8px' }}
                  label={`P${bug.priority}`}
                  variant={bug.priority == 0 ? 'filled' : 'outlined'}
                  color={bug.priority < 2 ? 'primary' : undefined}
                />
              ) : null}
            </Typography>
          </div>
        </AccordionSummary>
        <AccordionDetails>
          {alerts && alerts.length ? (
            <AlertTable
              alertBugs={alertBugs}
              alerts={alerts}
              tree={tree}
              bugs={bugs}
            />
          ) : (
            <>
              <Typography sx={{ opacity: '50%' }}>
                No alerts are currently linked to this bug.
              </Typography>
              <Typography sx={{ opacity: '50%' }}>
                To link an alert, click the
                <IconButton onClick={(e) => e.stopPropagation()}>
                  <BugReportIcon />
                </IconButton>
                icon on the right of the alert.
              </Typography>
            </>
          )}
        </AccordionDetails>
      </Accordion>
    </>
  );
};

interface AlertsProps {
  tree: TreeJson;
  alerts: AlertJson[] | undefined | null;
  bugs: Bug[];
  annotations: { [key: string]: AnnotationJson };
}
const Alerts = ({ tree, alerts, bugs, annotations }: AlertsProps) => {
  const [filter, setFilter] = useState('');
  if (!tree || !alerts) {
    return <></>;
  }
  const filtered = filterAlerts(alerts, filter);
  const categories = categorizeAlerts(filtered, annotations);

  // Add any bugs associated with issues that are not in the hotlist.
  // TODO: This probably needs to be pushed higher up so the details can be queried from Buganizer.
  for (const bug of Object.keys(categories.bugAlerts)) {
    if (bugs.filter((b) => b.number == bug).length == 0) {
      bugs.push(bugFromId(bug));
    }
  }

  return (
    <>
      <TextField
        id="input-with-icon-textfield"
        placeholder="Filter Alerts and Bugs"
        InputProps={{
          startAdornment: (
            <InputAdornment position="start">
              <SearchIcon />
            </InputAdornment>
          ),
        }}
        variant="outlined"
        fullWidth
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <AlertGroup
        groupName={'Consistent Failures'}
        alertBugs={categories.alertBugs}
        alerts={categories.consistentFailures}
        tree={tree}
        groupDescription="Failures that have occurred at least 2 times in a row and are not linked with a bug"
        defaultExpanded={true}
        bugs={bugs}
      />
      <AlertGroup
        groupName={'New Failures'}
        alertBugs={categories.alertBugs}
        alerts={categories.newFailures}
        tree={tree}
        groupDescription="Failures that have only been seen once and are not linked with a bug"
        defaultExpanded={false}
        bugs={bugs}
      />

      <Typography variant="h6" sx={{ margin: '24px 0 8px' }}>
        Bugs
      </Typography>
      {/* TODO: Get hotlist name */}
      {bugs.length == 0 ? (
        <Typography>There are currently no bugs in the hotlist.</Typography>
      ) : null}
      {bugs.map((bug) => {
        const numAlerts = categories.bugAlerts[bug.number]?.length || 0;
        if (filter != '' && numAlerts == 0) {
          return null;
        }
        return (
          <BugGroup
            key={bug.link}
            bug={bug}
            alertBugs={categories.alertBugs}
            alerts={categories.bugAlerts[bug.number]}
            tree={tree}
            bugs={bugs}
          />
        );
      })}
      {filter != '' && Object.keys(categories.bugAlerts).length == 0 && (
        <Typography>
          No alerts associated with bugs match your search filter, try changing
          or removing the search filter.
        </Typography>
      )}
    </>
  );
};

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
    queryKey: ['annotations', tree.name],
    queryFn: async () => {
      const response = await fetch(`api/v1/annotations/${tree.name}`);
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
