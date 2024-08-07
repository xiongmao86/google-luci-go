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

import { Close } from '@mui/icons-material';
import { Box, Dialog, DialogContent, DialogTitle } from '@mui/material';
import { DateTime } from 'luxon';
import { ReactNode } from 'react';

import { useLogGroupListDispatch, useLogGroupListState } from '../contexts';
import { FormData } from '../form_data';
import { VariantLine } from '../variant_line';

import { TestLogList, InvocationLogList } from './log_list';

export interface InvocationLogListDialogProps {
  readonly project: string;
  readonly form: FormData;
  readonly startTime: DateTime;
  readonly endTime: DateTime;
}

export function InvocationLogListDialog({
  project,
  form,
  startTime,
  endTime,
}: InvocationLogListDialogProps) {
  const state = useLogGroupListState();
  const { invocationLogGroupIdentifier } = state;
  if (!invocationLogGroupIdentifier) {
    return <></>;
  }
  const { variantUnion, artifactID } = invocationLogGroupIdentifier;
  return (
    <LogListDialogBase
      dialogHeader={
        <table>
          <tbody>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Variant union:
              </td>
              <td css={{ fontWeight: 400 }}>
                {variantUnion && <VariantLine variant={variantUnion} />}
              </td>
            </tr>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Log file:
              </td>
              <td css={{ fontWeight: 400 }}>{artifactID}</td>
            </tr>
          </tbody>
        </table>
      }
      logList={
        <InvocationLogList
          project={project}
          logGroupIdentifer={invocationLogGroupIdentifier}
          searchString={FormData.getSearchString(form)}
          startTime={startTime.toString()}
          endTime={endTime.toString()}
        />
      }
    />
  );
}

export interface TestLogListDialogProps {
  readonly project: string;
  readonly form: FormData;
  readonly startTime: DateTime;
  readonly endTime: DateTime;
}

export function TestLogListDialog({
  project,
  form,
  startTime,
  endTime,
}: TestLogListDialogProps) {
  const state = useLogGroupListState();
  const { testLogGroupIdentifier } = state;
  if (!testLogGroupIdentifier) {
    return <></>;
  }
  const { testID, variant, artifactID } = testLogGroupIdentifier;
  return (
    <LogListDialogBase
      dialogHeader={
        <table>
          <tbody>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Test ID:
              </td>
              <td css={{ fontWeight: 400 }}>{testID}</td>
            </tr>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Variant:
              </td>
              <td css={{ fontWeight: 400 }}>
                {variant && <VariantLine variant={variant} />}
              </td>
            </tr>
            <tr>
              <td width="1px" style={{ whiteSpace: 'nowrap' }}>
                Log file:
              </td>
              <td css={{ fontWeight: 400 }}>{artifactID}</td>
            </tr>
          </tbody>
        </table>
      }
      logList={
        <TestLogList
          project={project}
          logGroupIdentifer={testLogGroupIdentifier}
          searchString={FormData.getSearchString(form)}
          startTime={startTime.toString()}
          endTime={endTime.toString()}
        />
      }
    />
  );
}

interface LogListDialogBaseProps {
  readonly dialogHeader: ReactNode;
  readonly logList: ReactNode;
}

function LogListDialogBase({ dialogHeader, logList }: LogListDialogBaseProps) {
  const dispatch = useLogGroupListDispatch();

  return (
    <Dialog
      open
      onClose={() => dispatch({ type: 'dismiss' })}
      maxWidth={false}
      fullWidth
      disableScrollLock
      sx={{
        '& .MuiDialog-paper': {
          margin: 0,
          maxWidth: '100%',
          width: '100%',
          maxHeight: '70%',
          height: '70%',
          position: 'absolute',
          bottom: 0,
          borderRadius: 0,
          overscrollBehavior: 'contain',
        },
      }}
    >
      <DialogTitle
        sx={{
          padding: 0,
          display: 'grid',
          gridTemplateColumns: '1fr 24px',
          borderBottom: 'solid 1px var(--divider-color)',
          backgroundColor: 'var(--block-background-color)',
          fontSize: '16px',
        }}
      >
        {dialogHeader}
        <Box
          title="press esc to close the log group overlay"
          onClick={() => dispatch({ type: 'dismiss' })}
        >
          <Close
            css={{
              color: 'red',
              cursor: 'pointer',
              verticalAlign: 'bottom',
              paddingBottom: '4px',
            }}
          />
        </Box>
      </DialogTitle>
      <DialogContent>{logList}</DialogContent>
    </Dialog>
  );
}
