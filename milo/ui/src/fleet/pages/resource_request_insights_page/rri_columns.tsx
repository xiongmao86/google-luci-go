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

import { GridColDef } from '@mui/x-data-grid';
import { Duration } from 'luxon';

import { toIsoString, toLuxonDateTime } from '@/fleet/utils/dates';
import { DateOnly } from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/common_types.pb';
import {
  ResourceRequest,
  ResourceRequest_Status,
} from '@/proto/go.chromium.org/infra/fleetconsole/api/fleetconsolerpc/service.pb';

import { fulfillmentStatusDisplayValueMap } from './fulfillment_status';

export interface RriColumnDescriptor {
  id: string;
  gridColDef: GridColDef;
  assignValue: (rr: ResourceRequest, row: RriGridRow) => void;
  isDefault: boolean;
}

interface DateWithOverdueData {
  value: string;
  overdue: Duration;
}

// RriGridRow describes the fields within a row in the UI.
export interface RriGridRow {
  id: string;
  resource_details: string;
  expected_eta: string;
  fulfillment_status: string;
  material_sourcing_actual_delivery_date: DateWithOverdueData;
  build_actual_delivery_date: DateWithOverdueData;
  qa_actual_delivery_date: DateWithOverdueData;
  config_actual_delivery_date: DateWithOverdueData;
}

const getDateWithOverdueData = (
  resourceRequest: ResourceRequest,
  actualDeliveryDate?: DateOnly,
  targetDeliveryDate?: DateOnly,
): DateWithOverdueData => {
  if (resourceRequest.fulfillmentStatus === ResourceRequest_Status.COMPLETED) {
    return {
      value: toIsoString(actualDeliveryDate),
      overdue: Duration.fromObject({ days: 0 }),
    };
  }

  const overdue =
    actualDeliveryDate && targetDeliveryDate
      ? toLuxonDateTime(actualDeliveryDate)!.diff(
          toLuxonDateTime(targetDeliveryDate)!,
          'days',
        )
      : Duration.fromObject({ days: 0 });

  return {
    value: toIsoString(actualDeliveryDate),
    overdue: overdue,
  };
};

const renderDateCellWithOverdueIndicator = (date: DateWithOverdueData) => {
  return (
    <>
      <span>{date.value}</span>
      {date.overdue.days > 0 && (
        <span css={{ color: 'red', marginLeft: 20 }}>
          {'('}
          {date.overdue
            .shiftTo('years', 'months', 'weeks', 'days')
            .rescale()
            .toHuman({ unitDisplay: 'narrow' })}
          {')'}
        </span>
      )}
    </>
  );
};

export const rriColumns = [
  {
    id: 'rr_id',
    gridColDef: {
      field: 'id',
      headerName: 'RR ID',
      flex: 1,
    },
    assignValue: (rr, row) => (row.id = rr.rrId),
    isDefault: true,
  },
  {
    id: 'resource_details',
    gridColDef: {
      field: 'resource_details',
      headerName: 'Resource Details',
      flex: 1,
    },
    assignValue: (rr, row) => (row.resource_details = rr.resourceDetails),
    isDefault: true,
  },
  {
    id: 'expected_eta',
    gridColDef: {
      field: 'expected_eta',
      headerName: 'Estimated Delivery Date',
      flex: 1,
    },
    assignValue: (rr, row) => (row.expected_eta = toIsoString(rr.expectedEta)),
    isDefault: true,
  },
  {
    id: 'fulfillment_status',
    gridColDef: {
      field: 'fulfillment_status',
      headerName: 'Fulfillment Status',
      flex: 1,
    },
    assignValue: (rr, row) =>
      (row.fulfillment_status =
        rr.fulfillmentStatus !== undefined
          ? fulfillmentStatusDisplayValueMap[
              ResourceRequest_Status[
                rr.fulfillmentStatus
              ] as keyof typeof ResourceRequest_Status
            ]
          : ''),
    isDefault: true,
  },
  {
    id: 'material_sourcing_actual_delivery_date',
    gridColDef: {
      field: 'material_sourcing_actual_delivery_date',
      headerName: 'Material Sourcing Estimated Delivery Date',
      flex: 1,
      renderCell: (params) =>
        renderDateCellWithOverdueIndicator(
          (params.row as RriGridRow).material_sourcing_actual_delivery_date,
        ),
    },
    assignValue: (rr, row) =>
      (row.material_sourcing_actual_delivery_date = getDateWithOverdueData(
        rr,
        rr.procurementActualDeliveryDate,
        rr.procurementTargetDeliveryDate,
      )),
    isDefault: true,
  },
  {
    id: 'build_actual_delivery_date',
    gridColDef: {
      field: 'build_actual_delivery_date',
      headerName: 'Build Estimated Delivery Date',
      flex: 1,
      renderCell: (params) =>
        renderDateCellWithOverdueIndicator(
          (params.row as RriGridRow).build_actual_delivery_date,
        ),
    },
    assignValue: (rr, row) => {
      row.build_actual_delivery_date = getDateWithOverdueData(
        rr,
        rr.buildActualDeliveryDate,
        rr.buildTargetDeliveryDate,
      );
    },
    isDefault: true,
  },
  {
    id: 'qa_actual_delivery_date',
    gridColDef: {
      field: 'qa_actual_delivery_date',
      headerName: 'QA Estimated Delivery Date',
      flex: 1,
      renderCell: (params) =>
        renderDateCellWithOverdueIndicator(
          (params.row as RriGridRow).qa_actual_delivery_date,
        ),
    },
    assignValue: (rr, row) =>
      (row.qa_actual_delivery_date = getDateWithOverdueData(
        rr,
        rr.qaActualDeliveryDate,
        rr.qaTargetDeliveryDate,
      )),
    isDefault: true,
  },
  {
    id: 'config_actual_delivery_date',
    gridColDef: {
      field: 'config_actual_delivery_date',
      headerName: 'Config Estimated Delivery Date',
      flex: 1,
      renderCell: (params) =>
        renderDateCellWithOverdueIndicator(
          (params.row as RriGridRow).config_actual_delivery_date,
        ),
    },
    assignValue: (rr, row) =>
      (row.config_actual_delivery_date = getDateWithOverdueData(
        rr,
        rr.configActualDeliveryDate,
        rr.configTargetDeliveryDate,
      )),
    isDefault: true,
  },
] as const satisfies RriColumnDescriptor[];

export type ResourceRequestColumnKey = (typeof rriColumns)[number]['id'];
export type ResourceRequestColumnName =
  (typeof rriColumns)[number]['gridColDef']['headerName'];

export const DEFAULT_SORT_COLUMN: RriColumnDescriptor =
  rriColumns.find((c) => c.id === 'rr_id') ?? rriColumns[0];

export const rriColumnsByField: Record<keyof RriGridRow, RriColumnDescriptor> =
  rriColumns.reduce(
    (acc, column) => {
      acc[column.gridColDef.field] = column;
      return acc;
    },
    {} as Record<keyof RriGridRow, RriColumnDescriptor>,
  );

export const getColumnByField = (
  field: string,
): RriColumnDescriptor | undefined => {
  return rriColumns.find((c) => c.gridColDef.field === field);
};
