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

import DragHandleIcon from '@mui/icons-material/DragHandle';
import { Divider } from '@mui/material';
import { memo } from 'react';
import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels';

import { ArtifactsTree } from './artifacts_tree';

export const ResultLogs = memo(function ResultLogs() {
  return (
    <PanelGroup direction="horizontal">
      <Panel defaultSize={20}>
        <ArtifactsTree />
      </Panel>
      <PanelResizeHandle>
        <Divider
          sx={{
            padding: '0',
            '&:hover,&:active': {
              '&::before, &::after': {
                borderColor: 'blue',
              },
            },
          }}
          orientation="vertical"
          textAlign="center"
        >
          <DragHandleIcon
            sx={{
              height: '15px',
            }}
            fontSize="small"
          />
        </Divider>
      </PanelResizeHandle>
      <Panel></Panel>
    </PanelGroup>
  );
});
