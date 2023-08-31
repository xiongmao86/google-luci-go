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

import { useEffect, useMemo } from 'react';

import { useInfinitePrpcQuery } from '@/common/hooks/use_prpc_query';
import { MiloInternal } from '@/common/services/milo_internal';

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
  }, [fetchNextPage, isLoading, hasNextPage, data?.pages.length]);

  return (
    <ProjectListDisplay projects={filteredProjects} isLoading={isLoading} />
  );
}
