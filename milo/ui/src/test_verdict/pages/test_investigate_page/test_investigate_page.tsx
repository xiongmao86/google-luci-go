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

import styled from '@emotion/styled';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import { Box, Typography } from '@mui/material';
import { useState } from 'react';

import { RecoverableErrorBoundary } from '@/common/components/error_handling';
import {
  StyledAccordion,
  StyledAccordionDetails,
  StyledAccordionSummary,
  StyledTab,
  StyledTabs,
} from '@/common/components/gm3_styled_components';
import { TrackLeafRoutePageView } from '@/generic_libs/components/google_analytics';

const TopSectionContainer = styled(Box)({
  // Placeholder for top content (Header, Overview/Recommendation cards)
  // Add specific layout styles here if needed (e.g., display: flex for side-by-side cards)
});

const BottomSectionContainer = styled(Box)({
  // Container for Tabs and their content
  width: '100%',
});

export function TestInvestigatePage() {
  const [selectedTab, setSelectedTab] = useState(0);

  const handleTabChange = (_: React.SyntheticEvent, newValue: number) => {
    setSelectedTab(newValue);
  };

  const tagsPanelId = 'tags-content';
  const tagsHeaderId = 'tags-header';
  const artifactsPanelId = 'artifacts-content';
  const artifactsHeaderId = 'artifacts-header';

  return (
    <Box
      sx={{
        padding: 2,
        display: 'flex',
        flexDirection: 'column',
        height: '100%',
        gap: '36px',
      }}
    >
      {/* --- Top Section Placeholder --- */}
      <TopSectionContainer>
        <Typography
          variant="h5"
          sx={{ color: 'var(--gm3-color-on-surface-strong)', mb: 2 }}
        >
          Top Section Placeholder
        </Typography>
        <Box
          sx={{
            height: '300px',
            border: '1px dashed grey',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
          }}
        >
          (Header + Overview/Recommendation Cards Would Go Here)
        </Box>
      </TopSectionContainer>

      {/* --- Bottom Section (Tabs + Content) --- */}
      <BottomSectionContainer>
        {/* --- Corrected Tabs --- */}
        <StyledTabs
          value={selectedTab}
          onChange={handleTabChange}
          aria-label="Page Sections"
        >
          <StyledTab label="Test" />
          <StyledTab label="Invocation artifacts" />
          <StyledTab label="Invocation details" />
          <StyledTab label="Performance" />
          <StyledTab label="Changes" />
          <StyledTab label="Feature flags" />
        </StyledTabs>

        {/* --- Tab Content Area --- */}
        <Box sx={{ paddingTop: '24px' }}>
          {/* --- Content for Tab 0 ('Test') --- */}
          {selectedTab === 0 && (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: '16px' }}>
              <Typography sx={{ mb: 1 }}>
                Test Content Placeholder Area
              </Typography>

              {/* Tags Accordion */}
              <StyledAccordion>
                <StyledAccordionSummary
                  expandIcon={<ExpandMoreIcon />}
                  aria-controls={tagsPanelId} // Points to Details ID
                  id={tagsHeaderId} // This Summary's ID
                >
                  {/* Use Typography for consistent styling if needed */}
                  <Typography
                    sx={{
                      fontWeight: 400,
                      fontSize: '20px',
                      color: 'var(--gm3-color-on-surface-strong)',
                    }}
                  >
                    Tags
                  </Typography>
                </StyledAccordionSummary>
                <StyledAccordionDetails
                  id={tagsPanelId} /* Assign matching ID */
                >
                  <Typography>
                    Tag content goes here... (Placeholder)
                  </Typography>
                </StyledAccordionDetails>
              </StyledAccordion>

              {/* Artifacts Accordion */}
              <StyledAccordion defaultExpanded>
                <StyledAccordionSummary
                  expandIcon={<ExpandMoreIcon />}
                  aria-controls={artifactsPanelId} // Points to Details ID
                  id={artifactsHeaderId} // This Summary's ID
                >
                  <Typography
                    sx={{
                      fontWeight: 400,
                      fontSize: '20px',
                      color: 'var(--gm3-color-on-surface-strong)',
                    }}
                  >
                    Artifacts
                  </Typography>
                </StyledAccordionSummary>
                <StyledAccordionDetails
                  id={artifactsPanelId} /* Assign matching ID */
                >
                  <Typography>
                    Artifacts content (like the file tree/viewer) goes here...
                    (Placeholder)
                  </Typography>
                </StyledAccordionDetails>
              </StyledAccordion>

              {/* Add more content/accordions for the 'Test' tab if needed */}
            </Box>
          )}

          {/* --- Placeholders for other tabs --- */}
          {selectedTab === 1 && (
            <Typography>Invocation Artifacts Content Placeholder</Typography>
          )}
          {selectedTab === 2 && (
            <Typography>Invocation Details Content Placeholder</Typography>
          )}
          {selectedTab === 3 && (
            <Typography>Performance Content Placeholder</Typography>
          )}
          {selectedTab === 4 && (
            <Typography>Changes Content Placeholder</Typography>
          )}
          {selectedTab === 5 && (
            <Typography>Feature Flags Content Placeholder</Typography>
          )}
        </Box>
      </BottomSectionContainer>
    </Box>
  );
}

export function Component() {
  return (
    <TrackLeafRoutePageView contentGroup="test-investigate">
      <RecoverableErrorBoundary key="test-investigate">
        <TestInvestigatePage />
      </RecoverableErrorBoundary>
    </TrackLeafRoutePageView>
  );
}
