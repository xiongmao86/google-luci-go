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

import styled from '@emotion/styled';
import { Alert, AlertTitle, Link } from '@mui/material';
import { RouteObject, useRouteError } from 'react-router-dom';

import { genFeedbackUrl } from '@/common/tools/utils';

const ErrorDisplay = styled.pre({
  whiteSpace: 'pre-wrap',
  overflowWrap: 'break-word',
});

export function ErrorWrapper() {
  const error = useRouteError() as Error;

  return (
    <Alert severity="error">
      <AlertTitle>Error</AlertTitle>
      <ErrorDisplay>{error.message}</ErrorDisplay>
      <Link
        href={genFeedbackUrl(error.message, error.stack)}
        target="_blank"
        rel="noopener"
      >
        File a bug
      </Link>
    </Alert>
  );
}

/**
 * If a route doesn't have an error element, give it a default error element.
 *
 * Applied recursively to all routes.
 */
export function withErrorEle(
  routes: RouteObject[],
  ErrEle?: () => JSX.Element
): RouteObject[];
export function withErrorEle(
  route: RouteObject,
  ErrEle?: () => JSX.Element
): RouteObject;
export function withErrorEle(
  route: RouteObject | RouteObject[],
  ErrEle: () => JSX.Element = ErrorWrapper
): RouteObject | RouteObject[] {
  if (route instanceof Array) {
    return route.map((r) => withErrorEle(r, ErrEle));
  }

  // Handle index/non-index routes separately so TSC doesn't complain about
  // assigning index route properties to non-index route properties.
  if (route.index) {
    return {
      errorElement: <ErrEle />,
      ...route,
    };
  }

  return {
    errorElement: <ErrEle />,
    ...route,
    children: route.children?.map((r) => withErrorEle(r, ErrEle)),
  };
}
