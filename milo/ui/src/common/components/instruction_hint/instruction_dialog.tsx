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

import {
  Box,
  Dialog,
  DialogContent,
  DialogTitle,
  Tab,
  Tabs,
  Typography,
} from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { SetStateAction, useEffect, useState } from 'react';

import { DotSpinner } from '@/generic_libs/components/dot_spinner';
import {
  Instruction,
  InstructionTarget,
  TargetedInstruction,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/instruction.pb';
import { GetInstructionRequest } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
import { useResultDbClient } from '@/test_verdict/hooks/prpc_clients';

export interface InstructionDialogProps {
  readonly open: boolean;
  readonly onClose?: (event: Event) => void;
  readonly container?: HTMLDivElement;
  readonly instructionName: string;
  readonly title: string;
}

export function InstructionDialog({
  open,
  onClose,
  container,
  instructionName,
  title,
}: InstructionDialogProps) {
  // Load instruction.
  const client = useResultDbClient();

  // We fetch data only when this dialog is open.
  const [shouldFetch, setShouldFetch] = useState(false);
  const [currentTab, setCurrentTab] = useState(0); // State for active tab index

  const { isLoading, isError, data } = useQuery({
    ...client.GetInstruction.query(
      GetInstructionRequest.fromPartial({ name: instructionName }),
    ),
    enabled: shouldFetch,
  });

  useEffect(() => {
    if (open) {
      setShouldFetch(true);
    }
  }, [open]);

  const targetedInstructions = targetedInstructionMap(data);
  const handleTabChange = (
    e: React.SyntheticEvent<Element, Event>,
    newValue: SetStateAction<number>,
  ) => {
    e.stopPropagation();
    setCurrentTab(newValue);
  };

  return (
    <>
      <Dialog disablePortal open={open} onClose={onClose} container={container}>
        <DialogTitle>{title}</DialogTitle>
        <DialogContent>
          {targetedInstructions.size > 0 && (
            <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
              <Tabs value={currentTab} onChange={handleTabChange}>
                {[...targetedInstructions.keys()].map((target, index) => (
                  <Tab key={index} label={InstructionTarget[target]} />
                ))}
              </Tabs>
            </Box>
          )}
          <Box sx={{ paddingTop: 2 }}>
            {isLoading && <DotSpinner />}
            {isError && (
              <Typography
                component="span"
                sx={{ color: 'var(--failure-color)' }}
              >
                Error loading instruction
              </Typography>
            )}
            {targetedInstructions.size > 0 && (
              <Typography
                component="span"
                sx={{ color: 'var(--default-text-color)' }}
              >
                {
                  targetedInstructions.get(
                    [...targetedInstructions.keys()][currentTab],
                  )?.content
                }
              </Typography>
            )}{' '}
          </Box>
        </DialogContent>
      </Dialog>
    </>
  );
}

// targetedInstructionMap returns a mapping between target and targeted instruction.
// The map returned will be in ordered: LOCAL, REMOTE, PREBUILT.
function targetedInstructionMap(
  instruction: Instruction | undefined,
): Map<InstructionTarget, TargetedInstruction> {
  const map = new Map<InstructionTarget, TargetedInstruction>();
  if (instruction === undefined) {
    return map;
  }

  // The uniqueness of the target is guaranteed.
  for (const targetedInstruction of instruction.targetedInstructions) {
    for (const target of targetedInstruction.targets) {
      map.set(target, targetedInstruction);
    }
  }
  const sortedMap = new Map([...map.entries()].sort((a, b) => a[0] - b[0]));
  return sortedMap;
}
