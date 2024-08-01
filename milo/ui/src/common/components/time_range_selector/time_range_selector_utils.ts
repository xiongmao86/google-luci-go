// Copyright 2024 The LUCI Authors.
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

import { DateTime, Duration } from 'luxon';

export const relativeTimeOptions: { [key: string]: Duration<true> } = {
  'Last 1 day': Duration.fromObject({ days: 1 }),
  'Last 3 days': Duration.fromObject({ days: 3 }),
  'Last 7 days': Duration.fromObject({ days: 7 }),
};

export const customizeOptionName = 'Customize time range';

export type menuOption =
  | typeof customizeOptionName
  | keyof typeof relativeTimeOptions;

export const defaultMenuOption: menuOption = 'Last 3 days';

export const optionKey = 'time_option';
export const startTimeKey = 'start_time';
export const endTimeKey = 'end_time';

export type timeRangeSelectorKey =
  | typeof optionKey
  | typeof startTimeKey
  | typeof endTimeKey;

export const getSelectedOption = (params: URLSearchParams): menuOption =>
  (params.get(optionKey) as menuOption) || defaultMenuOption;

export const getStartEndTime = (params: URLSearchParams) => {
  const start = params.get(startTimeKey);
  const end = params.get(endTimeKey);
  return {
    startTime: start ? DateTime.fromISO(start).toUTC() : null,
    endTime: end ? DateTime.fromISO(end).toUTC() : null,
  };
};

// Client can use getAbsoluteStartEndTime to obtain the start and end based
// the current time range selected.
export const getAbsoluteStartEndTime = (
  params: URLSearchParams,
  now: DateTime,
) => {
  const option = getSelectedOption(params);
  if (option === customizeOptionName) {
    return getStartEndTime(params);
  }
  const endTime = now;
  const startTime = now.minus(relativeTimeOptions[option]);
  return { startTime, endTime };
};
