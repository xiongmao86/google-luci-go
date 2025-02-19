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

import { UseQueryOptions } from '@tanstack/react-query';

import { NonNullableProps } from '@/generic_libs/types';

export interface FieldsSchema {
  /**
   * A map of fields.
   *
   * Fields that includes the user input as a substring (case-insensitive) will
   * be suggested to the users.
   * Exact match (case-sensitive) are not suggested.
   */
  readonly [field: string]: FieldDef;
}

export interface FieldDef {
  readonly fields?: FieldsSchema;
  /**
   * A function that returns the values to be suggested to the users.
   */
  readonly getValues?: (partial: string) => readonly ValueDef[];
  /**
   * A function that returns the react-query to be used to retrieve value
   * suggestions.
   */
  // We don't care about the shape of the data returned from the `queryFn`.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  readonly fetchValues?: FetchValuesFn<any>;
}

export interface ValueDef {
  readonly text: string;
}

export type FetchValuesFn<T> = (partial: string) => ValueQueryOptions<T>;

export type ValueQueryOptions<T> =
  | Omit<UseQueryOptions<readonly ValueDef[]>, 'select'>
  // We don't care about the shape of the data returned from the `queryFn` when
  // `select` is specified.
  | NonNullableProps<
      UseQueryOptions<T, unknown, readonly ValueDef[]>,
      'select'
    >;

export interface Suggestion {
  readonly text: string;
  readonly apply: () => readonly [string, number];
}
