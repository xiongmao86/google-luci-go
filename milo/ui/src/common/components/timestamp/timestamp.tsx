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

import { DateTime } from 'luxon';

import { HtmlTooltip } from '@/common/components/html_tooltip';
import { LONG_TIME_FORMAT } from '@/common/tools/time_utils';

import { DEFAULT_EXTRA_ZONE_CONFIGS } from './constants';
import { TimeZoneConfig, Tooltip } from './tooltip';

export interface TimestampProps {
  readonly datetime: DateTime | undefined;
  /**
   * Defaults to `LONG_TIME_FORMAT`;
   */
  readonly format?: string;
  readonly extra?: {
    readonly zones?: readonly TimeZoneConfig[];
    /**
     * Defaults to `format`.
     */
    readonly format?: string;
  };
}

/**
 * Renders a timestamp.
 * Shows duration and addition timezone on hover.
 */
export function Timestamp(props: TimestampProps) {
  if (props.datetime === undefined) {
    return <span>No timestamp available</span>;
  }

  const datetime = props.datetime;
  const format = props.format ?? LONG_TIME_FORMAT;
  const extraZones = props.extra?.zones ?? DEFAULT_EXTRA_ZONE_CONFIGS;
  const extraFormat = props.extra?.format ?? format;

  return (
    <HtmlTooltip
      arrow
      title={
        <Tooltip datetime={datetime} format={extraFormat} zones={extraZones} />
      }
    >
      <span>{datetime.toFormat(format)}</span>
    </HtmlTooltip>
  );
}
