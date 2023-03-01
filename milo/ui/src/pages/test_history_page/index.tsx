// Copyright 2021 The LUCI Authors.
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

import { Close, Info } from '@mui/icons-material';
import { Button, Dialog, DialogContent, LinearProgress } from '@mui/material';
import { observer } from 'mobx-react-lite';
import { useEffect, useRef } from 'react';
import { useParams, useSearchParams } from 'react-router-dom';

import { DotSpinner } from '../../components/dot_spinner';
import { Hotkey } from '../../components/hotkey';
import { useStore } from '../../store';
import { GraphType } from '../../store/test_history_page';
import { DateAxis } from './date_axis';
import { DurationGraph } from './duration_graph';
import { DurationLegend } from './duration_legend';
import { FilterBox } from './filter_box';
import { GraphConfig } from './graph_config';
import { StatusGraph } from './status_graph';
import { DetailsTable, TestHistoryDetailsTableElement } from './test_history_details_table';
import { ConfigWidget } from './test_history_details_table/config_widget';
import { VariantDefTable } from './variant_def_table';

const LOADING_VARIANT_INFO_TOOLTIP =
  'It may take several clicks to find any new variant. ' +
  'If you know what your are looking for, please apply a filter instead. ' +
  'This will be improved the in future.';

export const TestHistoryPage = observer(() => {
  const { realm, testId } = useParams();
  const [searchParams, setSearchParams] = useSearchParams();
  const initialFilterText = searchParams.get('q');

  const store = useStore();
  const pageState = store.testHistoryPage;

  const detailsTableRef = useRef<null | TestHistoryDetailsTableElement>(null);

  if (!realm || !testId) {
    throw new Error('invariant violated: realm and testId should be set');
  }

  useEffect(() => {
    pageState.setParams(realm, testId);
  }, [pageState, realm, testId]);

  useEffect(
    () => {
      if (!initialFilterText) {
        return;
      }
      pageState.setFilterText(initialFilterText);
    },
    // Do not declare initialFilterText as a dep because we only want to set it
    // when the page is being intialized.
    [pageState]
  );

  // Update the querystring when filters are updated.
  useEffect(() => {
    setSearchParams({ ...(!pageState.filterText ? {} : { q: pageState.filterText }) }, { replace: true });
  }, [pageState.filterText]);

  useEffect(() => {
    pageState.entriesLoader?.loadFirstPage();
  }, [pageState.entriesLoader]);

  useEffect(() => {
    pageState.variantsLoader?.loadFirstPage();
  }, [pageState.variantsLoader]);

  return (
    <div
      css={{
        display: 'grid',
        width: '100%',
        minWidth: '800px',
        gridTemplateRows: 'auto auto 1fr',
      }}
    >
      <table
        css={{
          width: '100%',
          backgroundColor: 'var(--block-background-color)',
          padding: '6px 16px',
          fontFamily: "'Google Sans', 'Helvetica Neue', sans-serif",
          fontSize: '14px',
        }}
      >
        <tbody>
          <tr>
            <td
              css={{
                color: 'var(--light-text-color)',
                /* Shrink the first column */
                width: '0px',
              }}
            >
              Realm
            </td>
            <td>{realm}</td>
          </tr>
          <tr>
            <td css={{ color: 'var(--light-text-color)' }}>Test</td>
            <td>{testId}</td>
          </tr>
        </tbody>
      </table>
      <LinearProgress value={100} variant="determinate" />
      <FilterBox css={{ width: 'calc(100% - 10px)', margin: '5px' }} />
      <GraphConfig />
      <div
        css={{
          display: 'grid',
          margin: '0 5px',
          gridTemplateColumns: 'auto 1fr auto',
          gridTemplateRows: 'auto 1fr',
          gridTemplateAreas: `
          'v-table x-axis extra'
          'v-table graph extra'`,
        }}
      >
        <VariantDefTable css={{ gridArea: 'v-table' }} />
        <DateAxis css={{ gridArea: 'x-axis' }} />
        <div css={{ gridArea: 'graph' }}>
          {(() => {
            switch (pageState.graphType) {
              case GraphType.DURATION:
                return <DurationGraph />;
              case GraphType.STATUS:
                return <StatusGraph />;
            }
          })()}
        </div>
        {pageState.graphType === GraphType.DURATION ? <DurationLegend css={{ gridArea: 'extra' }} /> : ''}
      </div>
      <div css={{ padding: '5px' }}>
        Showing <i>{pageState.filteredVariants.length}</i>
        <span> </span>
        variant{pageState.filteredVariants.length === 1 ? '' : 's'} that
        <span> </span>
        <i>match{pageState.filteredVariants.length === 1 ? '' : 'es'} the filter</i>.
        {!(pageState.variantsLoader?.isLoading ?? true) && !pageState.variantsLoader?.loadedAll && (
          <>
            <span> </span>
            <span className="active-text" onClick={() => pageState.variantsLoader?.loadNextPage()}>
              [load more]
            </span>
            <span title={LOADING_VARIANT_INFO_TOOLTIP}>
              <Info fontSize="small" sx={{ verticalAlign: 'text-bottom' }} />
            </span>
          </>
        )}
        {(pageState.variantsLoader?.isLoading ?? true) && (
          <span className="active-text">
            loading <DotSpinner />
          </span>
        )}
      </div>
      <Dialog
        open={Boolean(pageState.selectedGroup)}
        onClose={() => pageState.setSelectedGroup(null)}
        maxWidth={false}
        fullWidth
        disableScrollLock
        sx={{
          '& .MuiDialog-paper': {
            margin: 0,
            maxWidth: '100%',
            width: '100%',
            maxHeight: '60%',
            height: '60%',
            position: 'absolute',
            bottom: 0,
            borderRadius: 0,
          },
        }}
      >
        <DialogContent sx={{ padding: 0 }}>
          <div
            css={{
              display: 'grid',
              gridTemplateColumns: 'auto 1fr auto auto',
              gridGap: '5px',
              height: '35px',
              padding: '5px 10px 3px 10px',
              position: 'sticky',
              top: '0px',
              background: 'white',
              zIndex: '3',
            }}
          >
            <ConfigWidget css={{ padding: '4px 5px 0px' }} />
            <div>{/* GAP */}</div>
            <div title="press x to expand/collapse all entries">
              <Hotkey hotkey="x" handler={() => detailsTableRef.current?.toggleAllVariants()}>
                <Button onClick={() => detailsTableRef.current?.toggleAllVariants(true)}>Expand All</Button>
                <Button onClick={() => detailsTableRef.current?.toggleAllVariants(false)}>Collapse All</Button>
              </Hotkey>
            </div>
            <div title="press esc to close the test variant details table">
              <Hotkey hotkey="esc" handler={() => pageState.setSelectedGroup(null)}>
                <Close
                  css={{
                    color: 'red',
                    cursor: 'pointer',
                    paddingTop: '5px',
                  }}
                  onClick={() => pageState.setSelectedGroup(null)}
                />
              </Hotkey>
            </div>
          </div>
          <DetailsTable ref={detailsTableRef} css={{ '--thdt-top-offset': '43px' }} />
        </DialogContent>
      </Dialog>
      {!pageState.selectedGroup && (
        <div
          css={{
            width: '100%',
            height: '60vh',
          }}
        />
      )}
    </div>
  );
});
