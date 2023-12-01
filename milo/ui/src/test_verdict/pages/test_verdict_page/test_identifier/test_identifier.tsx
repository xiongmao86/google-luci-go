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

import CancelIcon from '@mui/icons-material/Cancel';
import CheckCircleIcon from '@mui/icons-material/CheckCircle';
import QuestionMarkIcon from '@mui/icons-material/QuestionMark';
import RemoveCircleIcon from '@mui/icons-material/RemoveCircle';
import ReportIcon from '@mui/icons-material/Report';
import WarningIcon from '@mui/icons-material/Warning';
import Grid from '@mui/material/Grid';
import { upperFirst } from 'lodash-es';

import { VARIANT_STATUS_HUMAN_READABLE_MAP } from '@/common/constants';
import { TestVariantStatus } from '@/common/services/resultdb';

import { useTestVerdict } from '../context';

import { CLInfo } from './cl_info';

function getTestVariantStatusLabel(status: TestVariantStatus) {
  return upperFirst(VARIANT_STATUS_HUMAN_READABLE_MAP[status]);
}

function getTestStatusIconLabel(status: TestVariantStatus) {
  let icon;
  switch (status) {
    case TestVariantStatus.UNEXPECTED:
      icon = <CancelIcon className="unexpected" />;
      break;
    case TestVariantStatus.UNEXPECTEDLY_SKIPPED:
      icon = <ReportIcon className="unexpectedly-skipped" />;
      break;
    case TestVariantStatus.FLAKY:
      icon = <WarningIcon className="flaky" />;
      break;
    case TestVariantStatus.EXONERATED:
      icon = <RemoveCircleIcon className="exonerated" />;
      break;
    case TestVariantStatus.EXPECTED:
      icon = <CheckCircleIcon className="expected" />;
      break;
    case TestVariantStatus.TEST_VARIANT_STATUS_UNSPECIFIED:
    default:
      icon = <QuestionMarkIcon className="unspecified" />;
  }

  return (
    <>
      {icon}
      {getTestVariantStatusLabel(status)}:
    </>
  );
}

export function TestIdentifier() {
  const { status, testId } = useTestVerdict();

  return (
    <Grid item container rowGap={1}>
      <CLInfo />
      <Grid
        item
        container
        columnGap={1}
        alignItems="center"
        sx={{
          fontSize: '1.2rem',
          fontWeight: '700',
        }}
      >
        {getTestStatusIconLabel(status)} {testId}
      </Grid>
    </Grid>
  );
}
