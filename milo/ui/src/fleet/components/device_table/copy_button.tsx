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

import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import { Button, Snackbar } from '@mui/material';
import { GridApi } from '@mui/x-data-grid';
import copy from 'copy-to-clipboard';
import { RefObject, useCallback, useState } from 'react';

export interface CopyButtonProps {
  apiRef?: RefObject<GridApi>;
}

export function CopyButton({ apiRef }: CopyButtonProps) {
  const [open, setOpen] = useState(false);

  const handleCopy = useCallback(() => {
    if (!apiRef?.current) {
      return;
    }
    const data = apiRef.current.getDataAsCsv({
      includeHeaders: false,
      delimiter: '\t',
    });
    if (copy(data)) {
      setOpen(true);
    }
  }, [apiRef]);

  const handleClose = (
    _event?: React.SyntheticEvent | Event,
    reason?: string,
  ) => {
    if (reason !== 'clickaway') {
      setOpen(false);
    }
  };

  return (
    <>
      <Button onClick={handleCopy} startIcon={<ContentCopyIcon />}>
        Copy
      </Button>
      <Snackbar
        open={open}
        autoHideDuration={1500}
        onClose={handleClose}
        message="Copied to clipboard"
        anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}
      />
    </>
  );
}
