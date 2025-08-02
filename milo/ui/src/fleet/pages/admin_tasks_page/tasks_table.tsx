// Copyright 2025 The LUCI Authors.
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

import { Alert, AlertTitle } from '@mui/material';
import { GridColDef } from '@mui/x-data-grid';

import CentralizedProgress from '@/clusters/components/centralized_progress/centralized_progress';
import {
  getCurrentPageIndex,
  getPageSize,
  getPageToken,
  usePagerContext,
} from '@/common/components/params_pager';
import { getSwarmingTaskURL } from '@/common/tools/url_utils';
import { Pagination } from '@/fleet/components/device_table/pagination';
import { StyledGrid } from '@/fleet/components/styled_data_grid';
import {
  useGetCurrentUser,
  useUserAutorepairJobs,
} from '@/fleet/hooks/swarming_hooks';
import { colors } from '@/fleet/theme/colors';
import { DEVICE_TASKS_SWARMING_HOST } from '@/fleet/utils/builds';
import { prettyDateTime } from '@/fleet/utils/dates';
import { getErrorMessage } from '@/fleet/utils/errors';
import {
  getRowClassName,
  getTaskDuration,
  getTaskTagValue,
  prettifySwarmingState,
} from '@/fleet/utils/task_utils';
import { useSyncedSearchParams } from '@/generic_libs/hooks/synced_search_params';
import { useTasksClient, useUsersClient } from '@/swarming/hooks/prpc_clients';

const UNKNOWN_ROW_COUNT = -1;
const DEFAULT_PAGE_SIZE = 50;
const DEFAULT_PAGE_SIZE_OPTIONS = [10, 25, 50, 100];

export const TasksTable = ({
  swarmingHost = DEVICE_TASKS_SWARMING_HOST,
}: {
  swarmingHost?: string;
}) => {
  const [searchParams] = useSyncedSearchParams();
  const pagerCtx = usePagerContext({
    pageSizeOptions: DEFAULT_PAGE_SIZE_OPTIONS,
    defaultPageSize: DEFAULT_PAGE_SIZE,
  });

  const client = useTasksClient(swarmingHost);
  const user = useGetCurrentUser(swarmingHost);

client
  const autorepairTags = user?.email ? [`user:${user.email}`] : [];
  console.log("autorepairTags: ", autorepairTags);
  const taskData = useUserAutorepairJobs({
    client,
    tags: autorepairTags,
    limit: getPageSize(pagerCtx, searchParams),
    pageToken: getPageToken(pagerCtx, searchParams),
  });

  if (taskData.isError) {
    return (
      <Alert severity="error">
        {getErrorMessage(taskData.error, 'list tasks')}{' '}
      </Alert>
    );
  }

  if (taskData.isLoading) {
    return (
      <div css={{
        width: '100%',
        margin: '24px 0px',
      }}
      >
        <CentralizedProgress />
      </div>
    );
  }

  if(!taskData.tasks?.length) {
    return (
      <Alert severity="info">
        <AlertTitle>No recent autorepair jobs found.</AlertTitle>
        <p>
          No autorepair jobs triggered by you recently.
        </p>
      </Alert>
    );
  }
  print("taskData: ", taskData.tasks);

  const taskGridData = taskData.tasks.map((t) => ({
    id: t.taskId,
    task: t.name,
    started: prettyDateTime(t.startedTs),
    duration: getTaskDuration(t),
    result: prettifySwarmingState(t),
    buildVersion: getTaskTagValue(t, 'build'),
  }));

  const columns: GridColDef[] = [
    {
      field: 'task',
      headerName: 'Task',
      flex: 2,
      renderCell: (params) => {
        return (
          <a
            href={getSwarmingTaskURL(swarmingHost, params.id.toString())}
            target="_blank"
            rel="noreferrer"
          >
            {params.value}
          </a>
        );
      },
    },
        {
      field: 'buildVersion',
      headerName: 'Build version',
      flex: 1,
    },
    {
      field: 'result',
      headerName: 'Result',
      flex: 1,
    },
    {
      field: 'started',
      headerName: 'Started',
      flex: 1,
    },
    {
      field: 'duration',
      headerName: 'Duration',
      flex: 1,
    },
  ];

 return (
    <StyledGrid
      rows={taskGridData}
      columns={columns}
      slots={{ pagination: Pagination }}
      slotProps={{
        pagination: {
          pagerCtx: pagerCtx,
          nextPageToken: taskData.nextPageToken,
        },
      }}
      paginationMode="server"
      pageSizeOptions={pagerCtx.options.pageSizeOptions}
      paginationModel={{
        page: getCurrentPageIndex(pagerCtx),
        pageSize: getPageSize(pagerCtx, searchParams),
      }}
      rowCount={UNKNOWN_ROW_COUNT}
      disableColumnMenu
      disableColumnFilter
      disableRowSelectionOnClick
      getRowClassName={getRowClassName}
      sx={{
        '& .row--failure, .row--failure:hover': {
          backgroundColor: colors.red[100],
        },
        '& .row--pending, .row--pending:hover': {
          backgroundColor: colors.yellow[100],
        },
        '& .row--bot_died, .row--bot_died:hover': {
          backgroundColor: colors.grey[100],
        },
        '& .row--client_error, .row--client_error:hover': {
          backgroundColor: colors.orange[100],
        },
        '& .row--exception, .row--exception:hover': {
          backgroundColor: colors.purple[100],
        },
        '& .MuiDataGrid-row:hover': {
          filter: 'brightness(0.94)',
        },
      }}
    />
  );
};
