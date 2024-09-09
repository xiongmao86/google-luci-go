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

import { TabContext } from '@mui/lab';
import { Box, Tab, Tabs } from '@mui/material';
import { useEffect } from 'react';

import { useTree } from '@/monitoring/pages/monitoring_page/context';

import { DEFAULT_ALERT_TAB, useSelectedTab } from '../hooks';

import { AlertsTab } from './alerts_tab';
import { BugsTab } from './bugs_tab';

export function AlertTabs() {
  const tree = useTree();
  const [selectedTab, setSelectedTab] = useSelectedTab();

  // This should be only called once to select the default tab.
  useEffect(() => {
    if (selectedTab === null) {
      setSelectedTab(DEFAULT_ALERT_TAB);
    }
  }, [selectedTab, setSelectedTab]);

  if (!tree) {
    return <></>;
  }

  function handleTabChange(_: React.SyntheticEvent, newValue: string) {
    setSelectedTab(newValue);
  }

  return (
    <TabContext value={selectedTab || DEFAULT_ALERT_TAB}>
      <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
        <Tabs
          value={selectedTab || DEFAULT_ALERT_TAB}
          onChange={handleTabChange}
          aria-label="Alerts tabs"
        >
          <Tab value="untriaged" label="Untriaged" />
          <Tab value="bugs" label="Bugs" />
        </Tabs>
      </Box>
      <AlertsTab />
      <BugsTab />
    </TabContext>
  );
}
