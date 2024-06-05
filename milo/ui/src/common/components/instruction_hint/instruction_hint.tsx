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

import createCache, { EmotionCache } from '@emotion/cache';
import { CacheProvider } from '@emotion/react';
import { InfoOutlined } from '@mui/icons-material';
import {
  Dialog,
  DialogContent,
  DialogTitle,
  IconButton,
  styled,
} from '@mui/material';
import { customElement } from 'lit/decorators.js';
import { useState } from 'react';

import { ReactLitElement } from '@/generic_libs/components/react_lit_element';
import { consumer } from '@/generic_libs/tools/lit_context';

export interface InstructionHintProps {
  readonly instructionName: string;
}

export function InstructionHint({ instructionName }: InstructionHintProps) {
  const [open, setOpen] = useState(false);
  const StyledIconButton = styled(IconButton)`
    cursor: pointer;
    display: inline-block;
    vertical-align: center;
    width: 16px;
    height: 16px;
    border-radius: 2px;
    padding: 2px;
    margin-left: 5px;
    margin-right: 5px;
    &:hover {
      background-color: silver;
    }
    display: flex;
    justify-content: center;
    align-items: center;
  `;
  return (
    <>
      <StyledIconButton
        sx={{ '& svg': { fontSize: 18 } }}
        onClick={(e) => {
          e.stopPropagation();
          setOpen(true);
        }}
        role="button"
        aria-label="Instruction"
        title="Instruction"
      >
        <InfoOutlined />
      </StyledIconButton>

      <Dialog disablePortal open={open} onClose={() => setOpen(false)}>
        <DialogTitle>a dialog</DialogTitle>
        <DialogContent>{instructionName}</DialogContent>
      </Dialog>
    </>
  );
}

@customElement('instruction-hint')
@consumer
export class InstructionHintElement extends ReactLitElement {
  static get properties() {
    return {
      instructionName: {
        attribute: 'instruction-name',
        type: String,
      },
    };
  }

  private _instructionName = '';
  get instructionName() {
    return this._instructionName;
  }
  set instructionName(newVal: string) {
    if (newVal === this._instructionName) {
      return;
    }
    const oldVal = this._instructionName;
    this._instructionName = newVal;
    this.requestUpdate('instructionName', oldVal);
  }

  private cache: EmotionCache | undefined = undefined;

  renderReact() {
    // When the result name is provided by a lit context provider, its very
    // likely that this element is in a shadow DOM. Provide emotion cache at
    // this level so the CSS styles are carried over.
    if (!this.cache) {
      this.cache = createCache({
        key: 'instruction-hint',
        container: this,
      });
    }
    return (
      <CacheProvider value={this.cache}>
        {' '}
        <InstructionHint instructionName={this.instructionName} />
      </CacheProvider>
    );
  }
}
