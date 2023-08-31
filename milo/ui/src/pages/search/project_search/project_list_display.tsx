// Copyright 2023 The LUCI Authors.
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

import { ImageListItem, ImageListItemBar, Typography } from '@mui/material';
import { Link } from 'react-router-dom';

import { ProjectListItem } from '@/common/services/milo_internal';
import { DotSpinner } from '@/generic_libs/components/dot_spinner';

interface ProjectListDisplayProps {
  readonly projects: ProjectListItem[];
  readonly isLoading: boolean;
}

export function ProjectListDisplay({
  projects,
  isLoading,
}: ProjectListDisplayProps) {
  return (
    <>
      <div
        style={{
          display: 'flex',
          gap: '10px',
          flexWrap: 'wrap',
          justifyContent: 'center',
          margin: '0 auto',
        }}
      >
        {projects.map((project) => (
          <ImageListItem
            key={project.id}
            sx={{ width: '150px', height: '150px' }}
          >
            <Link
              to={`/ui/p/${project.id}/builders`}
              style={{
                display: 'block',
                height: '100%',
                color: '#000',
                textDecoration: 'none',
              }}
            >
              {project.logoUrl ? (
                <img
                  src={project.logoUrl}
                  alt={project.id}
                  style={{
                    objectFit: 'cover',
                    width: '100%',
                    height: '100%',
                  }}
                ></img>
              ) : (
                <Typography
                  variant="h1"
                  sx={{
                    textAlign: 'center',
                    objectFit: 'cover',
                    width: '100%',
                    height: '100%',
                  }}
                >
                  {project.id.slice(0, 2)}
                </Typography>
              )}
              <ImageListItemBar title={project.id} />
            </Link>
            {/* <a href={`/p/${project.id}`} aria-label={`Project ${project.id}`}>
                        </a> */}
          </ImageListItem>
        ))}
      </div>
      {isLoading && (
        <Typography component="span">
          Loading <DotSpinner />
        </Typography>
      )}
    </>
  );
}
