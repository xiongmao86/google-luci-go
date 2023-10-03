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

import './analyses_table.css';

import Alert from '@mui/material/Alert';
import AlertTitle from '@mui/material/AlertTitle';
import Box from '@mui/material/Box';
import CircularProgress from '@mui/material/CircularProgress';
import Paper from '@mui/material/Paper';
import Table from '@mui/material/Table';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import TableContainer from '@mui/material/TableContainer';
import TableHead from '@mui/material/TableHead';
import TablePagination from '@mui/material/TablePagination';
import TableRow from '@mui/material/TableRow';
import Typography from '@mui/material/Typography';
import { Dispatch, SetStateAction } from 'react';

import { Analysis, TestAnalysis } from '@/common/services/luci_bisection';

interface DisplayedRowsLabelProps {
  from: number;
}

interface PaginateAnalysesTableProps {
  response: {
    isLoading: boolean;
    isError: boolean;
    analyses: Analysis[] | TestAnalysis[];
    error: unknown;
    isFetching: boolean;
    isPreviousData: boolean;
  };
  headers: string[];
  children?: React.ReactNode;
  setPage: Dispatch<SetStateAction<number>>;
  setPageSize: Dispatch<SetStateAction<number>>;
  page: number;
  pageSize: number;
  pageTokens: Map<number, string>;
}

export const PaginateAnalysesTable = (props: PaginateAnalysesTableProps) => {
  const {
    response,
    headers,
    children,
    setPage,
    setPageSize,
    page,
    pageSize,
    pageTokens,
  } = props;
  const { isLoading, isError, analyses, error, isFetching, isPreviousData } =
    response;
  // TODO: implement sorting & filtering for certain columns

  const handleChangePage = (_: React.MouseEvent | null, newPage: number) => {
    setPage(newPage);
  };

  const handleChangeRowsPerPage = (
    event: React.ChangeEvent<HTMLInputElement>,
  ) => {
    // Set the new page size then reset to the first page of results
    setPageSize(parseInt(event.target.value, 10));
    setPage(0);
  };

  const labelDisplayedRows = ({ from }: DisplayedRowsLabelProps) => {
    if (analyses) {
      return `${from}-${from + analyses.length - 1}`;
    }
    return '';
  };

  if (isLoading) {
    return (
      <Box display="flex" justifyContent="center" alignItems="center">
        <CircularProgress />
      </Box>
    );
  }

  if (isError) {
    return (
      <div className="section" data-testid="list-analyses-table">
        <Alert severity="error">
          <AlertTitle>Failed to load analyses</AlertTitle>
          {/* TODO: display more error detail for input issues e.g.
                    Build not found, No analysis for that build, etc */}
          An error occurred when querying for existing analyses:
          <Box sx={{ padding: '1rem' }}>{`${error}`}</Box>
        </Alert>
      </div>
    );
  }

  if (analyses.length == 0) {
    return (
      <span className="data-placeholder" data-testid="list-analyses-table">
        No analyses
      </span>
    );
  }

  const nextPageToken = pageTokens.get((page + 1) * pageSize);
  const isLastPage = nextPageToken === undefined || nextPageToken === '';
  return (
    <Box data-testid="list-analyses-table">
      <TableContainer className="analyses-table-container" component={Paper}>
        <Table className="analyses-table" size="small">
          <TableHead>
            <TableRow>
              {headers.map((h) => (
                <TableCell key={h}>{h}</TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>{children}</TableBody>
        </Table>
      </TableContainer>
      <>
        {!isFetching || !isPreviousData ? (
          <TablePagination
            component="div"
            count={-1}
            page={page}
            onPageChange={handleChangePage}
            rowsPerPage={pageSize}
            rowsPerPageOptions={[25, 50, 100, 200]}
            onRowsPerPageChange={handleChangeRowsPerPage}
            labelDisplayedRows={labelDisplayedRows}
            // disable the "next" button if there are no more analyses
            nextIconButtonProps={{ disabled: isLastPage }}
          />
        ) : (
          <Box
            sx={{ padding: '1rem' }}
            display="flex"
            justifyContent="right"
            alignItems="center"
          >
            <CircularProgress size="1.25rem" />
            <Box sx={{ paddingLeft: '1rem' }}>
              <Typography variant="caption">Fetching analyses...</Typography>
            </Box>
          </Box>
        )}
      </>
    </Box>
  );
};
