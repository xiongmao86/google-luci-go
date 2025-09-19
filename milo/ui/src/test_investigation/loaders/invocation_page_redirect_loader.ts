// Copyright 2025 The LUCI Authors.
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

import type { LoaderFunctionArgs } from 'react-router';
import { redirect } from 'react-router';

/**
 * Redirects the old plural path (.../invocations/:id) to the new
 * singular path (.../invocation/:id), preserving all search params and hash,
 * and enforcing the ?invMode=legacy parameter.
 */
export const invocationPageRedirectLoader = ({
  request,
}: LoaderFunctionArgs) => {
  const url = new URL(request.url);

  // Replace the first occurrence of '/invocations/' with '/invocation/'
  const newPath = url.pathname.replace('/invocations/', '/invocation/');

  // Add the legacy mode parameter, preserving other existing params
  const searchParams = url.searchParams;
  searchParams.set('invMode', 'legacy');

  return redirect(`${newPath}?${searchParams.toString()}${url.hash}`);
};
