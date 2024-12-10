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

import VisibilityIcon from '@mui/icons-material/Visibility';
import { TabContext, TabPanel } from '@mui/lab';
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  IconButton,
  Link,
  Tab,
  Tabs,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from '@mui/material';
import FormControlLabel from '@mui/material/FormControlLabel';
import Switch from '@mui/material/Switch';
import { useEffect, useState } from 'react';

import { SearchInput } from '@/common/components/search_input';
import {
  useAlerts,
  useBugs,
  useTree,
} from '@/monitoringv2/pages/monitoring_page/context';
import {
  GenericAlert,
  BuilderAlert,
  StepAlert,
  TestAlert,
  AlertKind,
} from '@/monitoringv2/pages/monitoring_page/context/context';

import { AlertTable } from '../alert_table';

import { AlertGroup } from './alert_group';
import { BugGroup } from './bug_group';
import { DEFAULT_ALERT_TAB, useFilterQuery, useSelectedTab } from './hooks';

export function AlertTabs() {
  const [filter] = useFilterQuery('');
  const {
    alerts,
    builderAlerts,
    stepAlerts,
    testAlerts,
    alertsLoading,
    alertsLoadingStatus,
  } = useAlerts();
  const { bugs, bugsLoading, bugsError, isBugsError } = useBugs();
  const tree = useTree();
  const [selectedTab, setSelectedTab] = useSelectedTab();
  const [organizeBy, setOrganizeBy] = useState('builder' as AlertKind);
  const [showResolved, setShowResolved] = useState(false);

  // This should be only called once to select the default tab.
  useEffect(() => {
    if (selectedTab === null) {
      setSelectedTab(DEFAULT_ALERT_TAB);
    }
  }, [selectedTab, setSelectedTab]);

  if (!tree) {
    return <></>;
  }

  const organizedAlerts = organizeAlerts(
    organizeBy,
    showResolved,
    builderAlerts,
    stepAlerts,
    testAlerts,
  );
  const filtered = filterAlerts(organizedAlerts, filter);
  const unfilteredCategories = categorizeAlerts(organizedAlerts || []);
  const categories = categorizeAlerts(filtered);

  const bugsWithAlerts =
    (alerts && bugs?.filter((b) => alerts.some((a) => a.bug === b.number))) ||
    [];
  const bugsWithoutAlerts =
    (alerts && bugs?.filter((b) => !alerts.some((a) => a.bug === b.number))) ||
    [];

  const bugsErrorMessage =
    bugsError && bugsError instanceof Error ? bugsError.message : bugsError;

  function handleTabChange(_: React.SyntheticEvent, newValue: string) {
    setSelectedTab(newValue);
  }

  if (alertsLoading) {
    return (
      <>
        <CircularProgress />
        <Typography>{alertsLoadingStatus}</Typography>
      </>
    );
  }

  return (
    <>
      <AlertTable
        alerts={categories.consistentFailures}
        tree={tree}
        bugs={bugs || []}
      />
      <AlertGroup
        groupName={'Consistent Failures'}
        alerts={categories.consistentFailures}
        hiddenAlertsCount={
          unfilteredCategories.consistentFailures.length -
          categories.consistentFailures.length
        }
        tree={tree}
        groupDescription="Failures that have occurred at least 2 times in a row"
        defaultExpanded={true}
        bugs={bugs || []}
      />
      <AlertGroup
        groupName={'New Failures'}
        alerts={categories.newFailures}
        hiddenAlertsCount={
          unfilteredCategories.consistentFailures.length -
          categories.newFailures.length
        }
        tree={tree}
        groupDescription="Failures that have only been seen once"
        defaultExpanded={false}
        bugs={bugs || []}
      />
    </>
  );
}

