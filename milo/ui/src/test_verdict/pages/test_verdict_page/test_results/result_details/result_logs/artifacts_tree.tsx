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

import { LogsTreeNode, ObjectNode, VirtualTree } from '@chopsui/log-viewer';
import { Box, LinearProgress } from '@mui/material';
import { useMemo } from 'react';

import { Artifact } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/artifact.pb';

import { useArtifactsLoading, useCombinedArtifacts } from '../hooks';

import { useUpdateSelectedArtifact } from './hooks';

interface ArtifactTreeNode extends ObjectNode {
  artifact?: Artifact;
}

function buildArtifactsTree(artifacts: Artifact[]): ArtifactTreeNode {
  const rootName = artifacts[0].name.split('/')[0]; // Get the first part (root)
  const root: ArtifactTreeNode = { id: 0, name: rootName, children: [] };

  for (const artifact of artifacts) {
    const path = artifact.name;
    const parts = path.split('/').slice(1); // Skip the first part (root)
    let currentNode = root;

    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (part) {
        let childNode = currentNode.children.find((c) => c.name === part);

        if (!childNode) {
          childNode = { id: i + 1, name: part, children: [] };
          currentNode.children.push(childNode);
        }

        currentNode = childNode;
      }
    }
    currentNode.viewingsupported = true;
    currentNode.size = Number(artifact.sizeBytes);
    currentNode.url = artifact.fetchUrl;
    currentNode.artifact = artifact;
  }

  return root;
}

export function ArtifactsTree() {
  const artifacts = useCombinedArtifacts();
  const artifactsLoading = useArtifactsLoading();
  const artifactsTree = useMemo(() => {
    if (artifacts.length === 0) {
      return [];
    }
    return [buildArtifactsTree(artifacts)];
  }, [artifacts]);

  const updateSelectedArtifact = useUpdateSelectedArtifact();

  if (artifactsLoading || artifacts.length === 0) {
    return <LinearProgress />;
  }

  function handleLeafNodeClicked(node: ArtifactTreeNode) {
    if (node.artifact) {
      updateSelectedArtifact(node.artifact);
    }
  }

  return (
    <Box
      sx={{
        mb: 1,
        height: '100%',
        width: '100%',
      }}
    >
      <VirtualTree<ArtifactTreeNode>
        root={artifactsTree}
        isTreeCollapsed={false}
        itemContent={(index, row) => (
          <LogsTreeNode
            treeFontSize="body2"
            index={index}
            treeNodeData={row}
            labels={{
              nonSupportedLeafNodeTooltip: 'Unsupported artifact type',
              specialNodeInfoTooltip: 'Special node',
            }}
            onNodeSelect={() => {}}
            onNodeToggle={() => {}}
            treeNodeIndentation={32}
            onUnsupportedLeafNodeClick={() => {}}
            onLeafNodeClick={handleLeafNodeClicked}
          />
        )}
      />
    </Box>
  );
}
