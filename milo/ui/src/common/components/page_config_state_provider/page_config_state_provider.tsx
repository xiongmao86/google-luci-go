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

import {
  Dispatch,
  SetStateAction,
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from 'react';

const HasConfigContext = createContext<boolean>(false);

const ShowConfigDialogContext = createContext<boolean>(false);

interface ActionsContextValue {
  readonly setCurrentPageId: (id: string | null) => void;
  readonly setShowConfigDialog: Dispatch<SetStateAction<boolean>>;
}
const ActionsContext = createContext<ActionsContextValue | null>(null);

export interface PageConfigStateProviderProps {
  readonly children: React.ReactNode;
}

export function PageConfigStateProvider({
  children,
}: PageConfigStateProviderProps) {
  const [pageId, setPageId] = useState<string | null>(null);
  const [showConfigDialog, setShowConfigDialog] = useState(false);

  const latestPageId = useRef(pageId);

  const setCurrentPageId = useCallback((newPageId: string | null) => {
    if (
      latestPageId.current !== null &&
      newPageId !== null &&
      latestPageId.current !== newPageId
    ) {
      throw new Error(
        'cannot support two page config dialogs at the same time',
      );
    }
    latestPageId.current = newPageId;
    setPageId(newPageId);
  }, []);

  const actions = useMemo(
    () => ({
      setCurrentPageId,
      setShowConfigDialog,
    }),
    [setCurrentPageId],
  );

  return (
    <ActionsContext.Provider value={actions}>
      <HasConfigContext.Provider value={pageId !== null}>
        <ShowConfigDialogContext.Provider value={showConfigDialog}>
          {children}
        </ShowConfigDialogContext.Provider>
      </HasConfigContext.Provider>
    </ActionsContext.Provider>
  );
}

/**
 * Returns a dispatch function to toggle the page config dialog if there are
 * page specific configs.
 */
export function useSetShowPageConfig() {
  const actions = useContext(ActionsContext);
  if (actions === null) {
    throw new Error('useShowPageConfig must be used within PageConfigProvider');
  }

  const hasSettings = useContext(HasConfigContext);

  return hasSettings ? actions.setShowConfigDialog : null;
}

/**
 * Declares that the page has page-specific configs.
 *
 * @throws when there's already another mounted component that has page-specific
 * configs.
 *
 * @returns a boolean that indicates whether the config dialog should be
 * rendered, and a function to update it.
 */
export function usePageSpecificConfig() {
  const actions = useContext(ActionsContext);
  if (actions === null) {
    throw new Error(
      'usePageSpecificConfig must be used within PageConfigProvider',
    );
  }

  const shouldShowDialog = useContext(ShowConfigDialogContext);

  const componentId = useId();

  useEffect(() => {
    actions.setCurrentPageId(componentId);
    () => actions.setCurrentPageId(null);
  }, [actions, componentId]);

  return [shouldShowDialog, actions.setShowConfigDialog] as const;
}
