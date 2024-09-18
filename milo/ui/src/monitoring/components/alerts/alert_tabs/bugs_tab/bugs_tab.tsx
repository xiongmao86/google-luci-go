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

import { TabPanel } from '@mui/lab';
import { Alert, LinearProgress, Link, Typography } from '@mui/material';

import {
  useAlerts,
  useBugs,
  useTree,
} from '@/monitoring/pages/monitoring_page/context';

import { useCategorizedAlerts, useFilterQuery } from '../../hooks';
import { BugGroup } from '../alert_groups';

export function BugsTab() {
  const tree = useTree();
  const [filter] = useFilterQuery('');
  const categories = useCategorizedAlerts();
  const { alerts } = useAlerts();
  const { bugs, bugsLoading, bugsError, isBugsError } = useBugs();

  if (!tree) {
    return <></>;
  }

  const bugsWithAlerts =
    (alerts && bugs?.filter((b) => alerts.some((a) => a.bug === b.number))) ||
    [];
  const bugsWithoutAlerts =
    (alerts && bugs?.filter((b) => !alerts.some((a) => a.bug === b.number))) ||
    [];

  const bugsErrorMessage =
    bugsError && bugsError instanceof Error ? bugsError.message : bugsError;

  return (
    <TabPanel value="bugs">
      {bugsLoading ? <LinearProgress /> : null}
      {isBugsError ? (
        <Alert severity="error">
          Failed to fetch bugs: {`${bugsErrorMessage}`}
        </Alert>
      ) : null}
      {bugs?.length === 0 ? (
        <Typography>
          {tree.hotlistId ? (
            <>
              There are currently no alerts associated with bugs and the{' '}
              <Link
                href={`https://b.corp.google.com/hotlists/${tree.hotlistId}`}
                target="_blank"
                rel="noreferrer"
              >
                hotlist
              </Link>
              associated with this tree is empty.
            </>
          ) : (
            'There are no alerts associated with bugs and there is no hotlist associated with this tree.'
          )}
        </Typography>
      ) : null}
      {bugsWithAlerts.map((bug) => {
        const numAlerts = categories.bugAlerts[bug.number]?.length || 0;
        if (filter !== '' && numAlerts === 0) {
          return null;
        }
        return (
          <BugGroup
            key={bug.link}
            bug={bug}
            alerts={categories.bugAlerts[bug.number]}
            tree={tree}
          />
        );
      })}
      {bugsWithoutAlerts.map((bug) => {
        const numAlerts = categories.bugAlerts[bug.number]?.length || 0;
        if (filter !== '' && numAlerts === 0) {
          return null;
        }
        return (
          <BugGroup
            key={bug.link}
            bug={bug}
            alerts={categories.bugAlerts[bug.number]}
            tree={tree}
          />
        );
      })}
      {filter !== '' && Object.keys(categories.bugAlerts).length === 0 && (
        <Typography>
          No alerts associated with bugs match your search filter, try changing
          or removing the search filter.
        </Typography>
      )}
      <Typography sx={{ opacity: '70%', marginTop: '40px' }}>
        {tree.hotlistId ? (
          <>
            This view displays both bugs associated with current alerts and the
            bugs in the{' '}
            <Link
              href={`https://b.corp.google.com/hotlists/${tree.hotlistId}`}
              target="_blank"
              rel="noreferrer"
            >
              hotlist
            </Link>{' '}
            associated with this tree.
          </>
        ) : (
          'This view displays bugs associated with current alerts. There is no hotlist associated with this tree.'
        )}
      </Typography>
    </TabPanel>
  );
}
