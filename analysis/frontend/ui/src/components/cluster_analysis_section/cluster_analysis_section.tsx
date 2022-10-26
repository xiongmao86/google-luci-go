// Copyright 2022 The LUCI Authors.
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

import {
  useLocation,
  useNavigate,
} from 'react-router-dom';

import { styled } from '@mui/material/styles';
import Box from '@mui/material/Box';
import Container from '@mui/material/Container';
import Paper from '@mui/material/Paper';
import Tab from '@mui/material/Tab';
import TabContext, {
  useTabContext,
  getTabId,
} from '@mui/lab/TabContext';
import TabList from '@mui/lab/TabList';
import { TabPanelProps } from '@mui/lab/TabPanel';

import ExonerationsTable from '@/components/exonerations_table/exonerations_table';
import FailuresTable from '@/components/failures_table/failures_table';
import ImpactSection from '@/components/impact_section/impact_section';

interface Props {
  project: string;
  clusterAlgorithm: string;
  clusterId: string;
}

const TabPanelRoot = styled('div')(({
  theme,
}) => ({
  padding: theme.spacing(3),
}));

// TabPanel is a tab panel is that is always loaded. This is used to get around
// the default MUI tab mounting behaviour which only loads the tab when it is
// visible. Always having the tab content mounted allows for the content
// to be loaded in the background, avoiding network delay when the tab is
// finally shown.
const TabPanel = (props: TabPanelProps): JSX.Element => {
  const {
    children,
    value,
  } = props;

  const context = useTabContext();
  if (context === null) {
    throw new TypeError('No TabContext available');
  }

  const selectedTabId = context.value;
  const tabId = getTabId(context, value);

  return (
    <TabPanelRoot
      aria-labelledby={tabId}
      role='tabpanel'
      hidden={selectedTabId !== value}
    >
      {children}
    </TabPanelRoot>
  );
};

const ClusterAnalysisSection = ({
  project,
  clusterAlgorithm,
  clusterId,
}: Props) => {
  const location = useLocation();
  const navigate = useNavigate();

  const handleChange = (_: React.SyntheticEvent, newValue: string) => {
    navigate({ hash: '#' + newValue }, { replace: true });
  };

  const exonerationsAvailable = project == 'chromium' || project == 'chrome';

  let value = location.hash;
  if (value.length > 0) {
    // Cut off the leading '#'.
    value = value.slice(1);
  }
  if (value != 'overview' && value != 'recent-failures' && (!exonerationsAvailable || value != 'exonerations')) {
    // Default to a tab we know.
    value = 'overview';
  }

  return (
    <Paper data-cy="analysis-section" elevation={3} sx={{ pt: 2, pb: 2, mt: 1 }} >
      <Container maxWidth={false}>
        <TabContext value={value}>
          <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
            <TabList value={value} onChange={handleChange}>
              <Tab label='Overview' value='overview' />
              <Tab label='Recent Failures' value='recent-failures' />
              {
                exonerationsAvailable && (<Tab label='Exonerations' value='exonerations' />)
              }
            </TabList>
          </Box>
          <TabPanel value='overview'>
            <ImpactSection project={project} clusterAlgorithm={clusterAlgorithm} clusterId={clusterId} />
          </TabPanel>
          <TabPanel value='recent-failures'>
            <FailuresTable
              project={project}
              clusterAlgorithm={clusterAlgorithm}
              clusterId={clusterId}/>
          </TabPanel>
          {
            exonerationsAvailable && (
              <TabPanel value='exonerations'>
                <ExonerationsTable
                  clusterAlgorithm={clusterAlgorithm}
                  clusterId={clusterId}
                  project={project}/>
              </TabPanel>
            )
          }
        </TabContext>
      </Container>
    </Paper>
  );
};

export default ClusterAnalysisSection;
