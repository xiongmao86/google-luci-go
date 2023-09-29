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

import { useState } from 'react';

import { usePrpcQuery } from '@/common/hooks/prpc_query';
import {
  Analysis,
  LUCIBisectionService,
} from '@/common/services/luci_bisection';

import { AnalysisTableRow } from './analysis_table_row/analysis_table_row';
import { ListTable } from './list_table';

export const ListAnalysesTable = () => {
  // TODO: implement sorting & filtering for certain columns

  // The current page of analyses
  const [page, setPage] = useState<number>(0);

  // The page size to use when querying for analyses, and also the number
  // of rows to display in the table
  const [pageSize, setPageSize] = useState<number>(25);

  // A record of page tokens to get the next page of results; the key is the
  // index of the record to continue from
  // TODO: update the key once more query parameters are added
  const [pageTokens, setPageTokens] = useState<Map<number, string>>(
    new Map<number, string>([[0, '']]),
  );

  const response = usePrpcQuery({
    host: SETTINGS.luciBisection.host,
    Service: LUCIBisectionService,
    method: 'listAnalyses',
    request: {
      pageSize: pageSize,
      pageToken: pageTokens.get(page * pageSize) || '',
    },
    options: {
      keepPreviousData: true,
      onSuccess: (response) => {
        // Record the page token for the next page of analyses
        if (response.nextPageToken != null) {
          const nextPageStartIndex = (page + 1) * pageSize;
          setPageTokens(
            new Map(pageTokens.set(nextPageStartIndex, response.nextPageToken)),
          );
        }
      },
    },
  });

  const analyses: Analysis[] = response.data?.analyses || [];

  return (
    <ListTable
      response={{ ...response, analyses }}
      headers={[
        'BuildBucket ID',
        'Created time',
        'Status',
        'Failure type',
        'Duration',
        'Builder',
        'Culprit CL',
      ]}
      page={page}
      pageSize={pageSize}
      pageTokens={pageTokens}
      setPage={setPage}
      setPageSize={setPageSize}
    >
      {analyses.map((analysis) => (
        <AnalysisTableRow key={analysis.analysisId} analysis={analysis} />
      ))}
    </ListTable>
  );
};
