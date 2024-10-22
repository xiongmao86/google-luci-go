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

import { useEffect, useLayoutEffect } from 'react';
import { Helmet } from 'react-helmet';

import { UiPage } from '@/common/constants/view';

import {
  useProject,
  useSetCustomLayout,
  useSetProject,
  useSetSelectedPage,
} from './hooks';

export interface PageMetaProps {
  title: string;
  selectedPage?: UiPage;
  project?: string;
  customLayout?: React.FC;
}

/**
 * Handles setting the sidebar selected item and title of the page.
 */
export const PageMeta = ({
  title,
  selectedPage,
  project,
  customLayout,
}: PageMetaProps) => {
  const setProject = useSetProject();
  const setSelectedPage = useSetSelectedPage();
  const currentProject = useProject();

  const setCustomLayout = useSetCustomLayout();

  useEffect(() => {
    setSelectedPage(selectedPage);
    setProject(project || currentProject);
  }, [currentProject, project, selectedPage, setProject, setSelectedPage]);

  // Using LayoutEffect avoids the flicker of the old layout
  useLayoutEffect(() => {
    if (customLayout) {
      setCustomLayout(customLayout);
    }
    return () => {
      setCustomLayout(undefined);
    };
  }, [customLayout, setCustomLayout]);

  return (
    <Helmet titleTemplate="%s | LUCI" defaultTitle="LUCI">
      {title && <title>{title}</title>}
    </Helmet>
  );
};
