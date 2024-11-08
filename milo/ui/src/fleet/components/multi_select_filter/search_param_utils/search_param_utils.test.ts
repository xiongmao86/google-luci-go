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

import { SelectedFilters } from '../types';

import { parseFilters, stringifyFilters } from './search_param_utils';

const testCases = [
  [{}, ''],
  [
    {
      firstLevel: {
        secondLevel: true,
      },
    },
    'firstLevel.secondLevel = true',
  ],
  [
    {
      firstLevel: {
        secondLevel1: true,
        secondLevel2: true,
      },
    },
    'firstLevel.secondLevel1 = true firstLevel.secondLevel2 = true',
  ],
  [
    {
      firstLevel1: {
        secondLevel1: true,
        secondLevel2: true,
      },
      firstLevel2: {
        secondLevel1: true,
        secondLevel2: true,
      },
    },
    'firstLevel1.secondLevel1 = true firstLevel1.secondLevel2 = true firstLevel2.secondLevel1 = true firstLevel2.secondLevel2 = true',
  ],
] satisfies [SelectedFilters, string][];

describe('multi_select_search_param_utils', () => {
  describe('stringifyFilters', () => {
    it.each(testCases)('stringifyFilters(%o)', (input, expectedOutput) => {
      expect(stringifyFilters(input)).toBe(expectedOutput);
    });
  });
  describe('parseFilters', () => {
    it.each(testCases.map(([a, b]) => [b, a]))(
      'parseFilters(%s)',
      (input, expectedOutput) => {
        expect(parseFilters(input)).toEqual(expectedOutput);
      },
    );
  });
});
