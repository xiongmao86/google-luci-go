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

import { GridColumnVisibilityModel } from '@mui/x-data-grid';

import {
  getVisibilityModel,
  getVisibleColumns,
  visibleColumnsUpdater,
} from './search_param_utils';

const DEFAULT_COLUMNS = ['column1', 'column2', 'column3'];

describe('data_table_search_param_utils', () => {
  describe('getVisibleColumns', () => {
    it('should return default model when no columns are specified in URL and none are saved in local storage', () => {
      expect(
        getVisibleColumns(new URLSearchParams(''), DEFAULT_COLUMNS, undefined),
      ).toEqual(DEFAULT_COLUMNS);
    });

    it('should return visibility model based on URL params', () => {
      const expectedVisibilityModel = ['column1', 'column3'];
      expect(
        getVisibleColumns(
          new URLSearchParams('c=column1&c=column3'),
          DEFAULT_COLUMNS,
          undefined,
        ),
      ).toEqual(expectedVisibilityModel);
    });

    it('should priorities URL params over local storage', () => {
      const expectedVisibilityModel = ['column1', 'column3'];
      expect(
        getVisibleColumns(
          new URLSearchParams('c=column1&c=column3'),
          DEFAULT_COLUMNS,
          ['column1', 'column69'],
        ),
      ).toEqual(expectedVisibilityModel);
    });

    it('should use local storage when URL params are missing', () => {
      const expectedVisibilityModel = ['column1', 'column3'];
      expect(
        getVisibleColumns(new URLSearchParams(''), DEFAULT_COLUMNS, [
          'column1',
          'column3',
        ]),
      ).toEqual(expectedVisibilityModel);
    });
  });

  describe('visibleColumnsUpdater', () => {
    it('should delete columns param when new model equals default', () => {
      const newColumnVisibilityModel: GridColumnVisibilityModel = {
        column1: true,
        column2: true,
      };
      const updatedParams = visibleColumnsUpdater(
        newColumnVisibilityModel,
        DEFAULT_COLUMNS,
      )(new URLSearchParams('c=column1&c=column2'));
      expect(updatedParams.toString()).toBe('');
    });
  });

  describe('getVisibilityModel', () => {
    it('should ignore columns set to visible that dont really exists', () => {
      const newColumnVisibilityModel: GridColumnVisibilityModel = {
        column1: true,
        column2: false,
        column3: false,
      };

      expect(
        getVisibilityModel(
          ['column1', 'column2', 'column3'],
          ['column1', 'potato'],
        ),
      ).toEqual(newColumnVisibilityModel);
    });
  });
});
