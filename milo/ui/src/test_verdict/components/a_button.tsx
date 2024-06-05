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
import { Button, Dialog, DialogContent, DialogTitle } from '@mui/material';
import { customElement } from 'lit/decorators.js';
import { useState } from 'react';

import { ReactLitElement } from '@/generic_libs/components/react_lit_element';
import { consumer } from '@/generic_libs/tools/lit_context';

export interface AButtonProps {
  readonly testId: string;
}

export function AButton({ testId }: AButtonProps) {
  const [open, setOpen] = useState(false);

  return (
    <>
      <Button
        onClick={(e) => {
          e.stopPropagation();
          setOpen(true);
        }}
      >
        {testId}
      </Button>
      <Dialog disablePortal open={open} onClose={() => setOpen(false)}>
        <DialogTitle>a dialog</DialogTitle>
        <DialogContent>content</DialogContent>
      </Dialog>
    </>
  );
}

@customElement('a-button')
@consumer
export class AButtonElement extends ReactLitElement {
  static get properties() {
    return {
      testId: {
        attribute: 'test-id',
        type: String,
      },
    };
  }

  private _testId = '';
  get testId() {
    return this._testId;
  }
  set testId(newVal: string) {
    if (newVal === this._testId) {
      return;
    }
    const oldVal = this._testId;
    this._testId = newVal;
    this.requestUpdate('testId', oldVal);
  }

  private cache: EmotionCache | undefined = undefined;

  renderReact() {
    // When the result name is provided by a lit context provider, its very
    // likely that this element is in a shadow DOM. Provide emotion cache at
    // this level so the CSS styles are carried over.
    if (!this.cache) {
      this.cache = createCache({
        key: 'text-artifact',
        container: this,
      });
    }
    return (
      <CacheProvider value={this.cache}>
        {' '}
        <AButton testId={this.testId} />
      </CacheProvider>
    );
  }
}
