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

import { Box, Typography } from '@mui/material';
import { useEffect, useMemo, useState } from 'react';

import { useInfinitePrpcQuery } from '@/common/hooks/prpc_query/use_infinite_prpc_query';
import { MiloInternal, ProjectItem } from '@/common/services/milo_internal';

import { ProjectListDisplay } from './project_list_display';

interface ProjectListProps {
  readonly searchQuery: string;
}

export function ProjectList({ searchQuery }: ProjectListProps) {
  const { data, isError, error, isLoading, fetchNextPage, hasNextPage } =
    useInfinitePrpcQuery({
      host: '',
      insecure: location.protocol === 'http:',
      Service: MiloInternal,
      method: 'listProjects',
      request: {
        pageSize: 10000,
      },
    });

  if (isError) {
    throw error;
  }

  // Computes `projects` separately so it's not re-computed when only
  // `searchQuery` is updated.
  const projects = useMemo(
    () =>
      data?.pages
        .flatMap((p) => p.projects || [])
        .map((p) => {
          return [
            p,
            // Pre-compute to support case-insensitive searching.
            p.id.toLowerCase(),
          ] as const;
        }) || [],
    [data],
  );

  const [recentProjects, setRecentProjects] = useState<ProjectItem[]>([]);
  useEffect(() => {
    const ids = loadRecentProjects();
    setRecentProjects(
      ids.map(
        (id) =>
          projects.filter(([project, _]) => project.id == id)?.[0]?.[0] || {
            id,
          },
      ),
    );
  }, [projects]);

  // Filter & group builders.
  const filteredProjects = useMemo(() => {
    const parts = searchQuery.toLowerCase().split(' ');
    return projects
      .filter(([_, lowerCaseProject]) =>
        parts.every((part) => lowerCaseProject.includes(part)),
      )
      .map(([project, _]) => project);
  }, [projects, searchQuery]);

  // Keep loading builders until all pages are loaded.
  useEffect(() => {
    if (!isLoading && hasNextPage) {
      fetchNextPage();
    }
  }, [fetchNextPage, isLoading, hasNextPage]);

  return (
    <>
      {searchQuery == '' && (
        <>
          {recentProjects.length > 0 && (
            <>
              <Box sx={{ textAlign: 'center' }}>
                <Typography variant="caption">Recent Projects</Typography>
              </Box>
              <ProjectListDisplay
                projects={recentProjects}
                isLoading={isLoading}
                onSelectProjectNotification={saveRecentProject}
                variant="large"
              />
            </>
          )}
          <Box sx={{ textAlign: 'center', mt: 5 }}>
            <Typography variant="caption">
              {searchQuery == '' ? 'All' : 'Filtered'} Projects
            </Typography>
          </Box>
        </>
      )}
      {filteredProjects.length > 0 ? (
        <ProjectListDisplay
          projects={filteredProjects}
          isLoading={isLoading}
          onSelectProjectNotification={saveRecentProject}
        />
      ) : (
        <Box sx={{ textAlign: 'center' }}>
          <Typography>No projects match your filter.</Typography>
        </Box>
      )}
    </>
  );
}

const RECENTLY_SELECTED_PROJECTS_KEY = 'recentlySelectedProjects';
const saveRecentProject = (projectId: string) => {
  let oldProjects: string[];
  try {
    oldProjects = JSON.parse(
      localStorage.getItem(RECENTLY_SELECTED_PROJECTS_KEY) || '[]',
    );
  } catch {
    oldProjects = [];
  }
  const index = oldProjects.indexOf(projectId);
  if (index != -1) {
    oldProjects.splice(index, 1);
  }
  const newProjects = [projectId, ...oldProjects.slice(0, 3)];
  localStorage.setItem(
    RECENTLY_SELECTED_PROJECTS_KEY,
    JSON.stringify(newProjects),
  );
};

const loadRecentProjects = (): string[] => {
  try {
    return JSON.parse(
      localStorage.getItem(RECENTLY_SELECTED_PROJECTS_KEY) || '[]',
    );
  } catch {
    return [];
  }
};
