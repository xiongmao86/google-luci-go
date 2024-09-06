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
import { LinearProgress } from '@mui/material';

import {
  useAlerts,
  useBugs,
  useTree,
} from '@/monitoring/pages/monitoring_page/context';

import {
  useCategorizedAlerts,
  useUnfilteredUncategorizedAlerts,
} from '../../hooks';
import { AlertGroup } from '../alert_groups';

export function AlertsTab() {
  const { bugs } = useBugs();
  const { alertsLoading } = useAlerts();
  const tree = useTree();
  const categories = useCategorizedAlerts();
  const unfilteredCategories = useUnfilteredUncategorizedAlerts();
  if (!tree) {
    return <></>;
  }
  return (
    <TabPanel value="untriaged">
      {alertsLoading && <LinearProgress />}
      <AlertGroup
        groupName="Untriaged Consistent Failures"
        alerts={categories.consistentFailures}
        hiddenAlertsCount={
          unfilteredCategories.consistentFailures.length -
          categories.consistentFailures.length
        }
        tree={tree}
        groupDescription="Failures that have occurred at least 2 times in a row and are not linked with a bug"
        defaultExpanded={true}
        bugs={bugs || []}
      />

      <AlertGroup
        groupName="Untriaged New Failures"
        alerts={categories.newFailures}
        hiddenAlertsCount={
          unfilteredCategories.consistentFailures.length -
          categories.newFailures.length
        }
        tree={tree}
        groupDescription="Failures that have only been seen once and are not linked with a bug"
        defaultExpanded={false}
        bugs={bugs || []}
      />
    </TabPanel>
  );
}
