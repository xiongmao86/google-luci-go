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

import AutoAwesomeIcon from '@mui/icons-material/AutoAwesome';
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  Divider,
  IconButton,
  LinearProgress,
  Typography,
} from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useMemo, useState } from 'react';

import { useTestVariantBranchesClient } from '@/analysis/hooks/prpc_clients';
import { SanitizedHtml } from '@/common/components/sanitized_html';
import { renderMarkdown } from '@/common/tools/markdown/utils';
import { AlertReasonTestJson } from '@/monitoring/util/server_json';

interface Props {
  test: AlertReasonTestJson;
  project: string;
}

export function AIAnalysis({ test, project }: Props) {
  const client = useTestVariantBranchesClient();
  const [open, setOpen] = useState(false);
  const [showPrompt, setShowPrompt] = useState(false);

  const {
    data: aiData,
    refetch: refetchAIAnalysis,
    isLoading,
    isError,
  } = useQuery({
    ...client.QueryChangepointAIAnalysis.query({
      project: project,
      refHash: test.ref_hash,
      testId: test.test_id,
      variantHash: test.variant_hash,
      startSourcePosition: String(test.regression_start_position),
      promptOptions: {
        prefix: '',
        suffix: '',
      },
    }),
    enabled: false,
    refetchOnMount: false,
    refetchOnWindowFocus: false,
  });

  const aiHTML = useMemo(
    () =>
      aiData?.analysisMarkdown ? renderMarkdown(aiData.analysisMarkdown) : null,
    [aiData],
  );

  const handleClickOpen = () => {
    if (!aiData) {
      refetchAIAnalysis();
    }
    setOpen(true);
  };

  const handleClose = () => {
    if (isLoading) {
      return;
    }
    setOpen(false);
  };

  const handleTogglePrompt = () => {
    setShowPrompt(!showPrompt);
  };

  return (
    <>
      <IconButton
        title="Analyze culprit"
        color="primary"
        aria-label="delete"
        onClick={handleClickOpen}
      >
        <AutoAwesomeIcon />
      </IconButton>
      <Dialog
        onClose={handleClose}
        fullWidth
        open={open}
        scroll="paper"
        maxWidth="xl"
        aria-labelledby="scroll-dialog-title"
        aria-describedby="scroll-dialog-description"
      >
        <DialogTitle id="scroll-dialog-title">AI cuplrit analysis</DialogTitle>
        <DialogContent dividers>
          {isLoading && <LinearProgress />}
          {showPrompt && (
            <>
              <h3>Prompt:</h3>
              <Typography
                sx={{
                  mb: 1,
                }}
              >
                {aiData?.prompt}
              </Typography>
              <Divider orientation="horizontal" />
            </>
          )}
          {aiHTML && (
            <DialogContentText id="scroll-dialog-description" tabIndex={-1}>
              <SanitizedHtml html={aiHTML} />
            </DialogContentText>
          )}
          {isError && <Alert severity="error">{'Failed to load'}</Alert>}
        </DialogContent>
        {aiData?.prompt && (
          <DialogActions>
            <Button onClick={handleTogglePrompt}>Toggle prompt</Button>
          </DialogActions>
        )}
      </Dialog>
    </>
  );
}
