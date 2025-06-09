// Copyright 2025 The LUCI Authors.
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
import { Alert, CircularProgress, Slider, TextField } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import { OptionComponentProps } from '@/fleet/components/filter_dropdown/filter_dropdown';
import { useFleetConsoleClient } from '@/fleet/hooks/prpc_clients';

import {
  RangeFilterData,
  ResourceRequestInsightsOptionComponentProps,
} from './use_rri_filters';

const DEFAULT_MIN_VALUE = 0;
const DEFAULT_MAX_VALUE = 10000;

const Container = styled.div`
  display: flex;
  justify-content: center;
  align-items: center;
  height: 100%;
  width: 100%;
  padding: 10px;
  box-sizing: border-box;
`;

/**
 * Currently only supports accepted quantity
 */
export const RangeFilter = ({
  optionComponentProps: { onFiltersChange, onClose, filters, option },
}: OptionComponentProps<ResourceRequestInsightsOptionComponentProps>) => {
  useEffect(() => () => onClose(), [onClose]);

  const client = useFleetConsoleClient();
  const query = useQuery(
    client.GetResourceRequestsMultiselectFilterValues.query({}),
  );

  const possibleValues = query.data?.acceptedQuantity ?? [];
  const min = Math.min(...possibleValues);
  const max = Math.max(...possibleValues);

  const value = filters
    ? (filters[option.value] as RangeFilterData | undefined)
    : { min: undefined, max: undefined };
  const [currentValue, setCurrentValue] = useState<[number, number]>([
    value?.min ?? DEFAULT_MIN_VALUE,
    value?.max ?? DEFAULT_MAX_VALUE,
  ]);

  useEffect(() => {
    setCurrentValue([min, max]);
  }, [min, max]);

  const onChange = (newValues: RangeFilterData) => {
    onFiltersChange({
      ...filters,
      [option.value]: newValues,
    });
  };

  const isCurrentValueValid = () => {
    if (!currentValue[0] || !currentValue[1]) {
      return true;
    }
    if (currentValue[0] < 0 || currentValue[1] > max) {
      return false;
    }
    return currentValue[0] <= currentValue[1];
  };

  if (query.isLoading) {
    return (
      <Container>
        <CircularProgress />
      </Container>
    );
  }

  if (query.isError) {
    return (
      <Container>
        <Alert css={{ width: '100%' }} severity="error">
          {query.error.message}
        </Alert>
      </Container>
    );
  }

  if (!query.data) {
    return (
      <Container>
        <Alert css={{ width: '100%' }} severity="error">
          Unexpected error
        </Alert>
      </Container>
    );
  }

  return (
    // disabling eslint warning - we want to clear the default behavior of targeting the search bar when typing in the inputs
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions
    <div
      css={{
        display: 'flex',
        flexDirection: 'column',
        gap: 20,
        width: 300,
        padding: '12px 20px',
        alignItems: 'center',
      }}
      onKeyDown={(e) => e.stopPropagation()}
    >
      <div css={{ padding: '0 8px', width: '100%', boxSizing: 'border-box' }}>
        <Slider
          min={min}
          max={max}
          value={[value?.min ?? min, value?.max ?? max]}
          disableSwap
          onChange={(_, v) => {
            const newVal = v as [number, number];
            onChange({ min: newVal[0], max: newVal[1] });
            setCurrentValue(newVal);
          }}
        />
      </div>
      <div
        css={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          gap: 8,
        }}
      >
        <TextField
          error={!isCurrentValueValid()}
          value={currentValue[0]}
          label="Min"
          type="number"
          slotProps={{
            inputLabel: {
              shrink: true,
            },
          }}
          onChange={(e) => {
            let parsed: number | undefined = parseInt(e.target.value);
            if (isNaN(parsed)) {
              parsed = min;
            }
            setCurrentValue([parsed, currentValue[1]]);
            if (
              value?.max === undefined ||
              parsed === undefined ||
              value.max >= parsed
            ) {
              onChange({
                min: parsed,
                max: value?.max,
              });
            }
          }}
        />
        <span>-</span>
        <TextField
          error={!isCurrentValueValid()}
          value={currentValue[1]}
          label="Max"
          slotProps={{
            inputLabel: {
              shrink: true,
            },
          }}
          type="number"
          onChange={(e) => {
            let parsed: number | undefined = parseInt(e.target.value);
            if (isNaN(parsed)) {
              parsed = max;
            }
            setCurrentValue([currentValue[0], parsed]);
            if (
              value?.min === undefined ||
              parsed === undefined ||
              value.min <= parsed
            ) {
              onChange({
                min: value?.min,
                max: parsed,
              });
            }
          }}
        />
      </div>
    </div>
  );
};
