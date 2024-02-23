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

import { css, html } from 'lit';
import { customElement } from 'lit/decorators.js';
import { computed, makeObservable, observable } from 'mobx';
import { IPromiseBasedObservable, fromPromise } from 'mobx-utils';

import { ARTIFACT_LENGTH_LIMIT } from '@/common/constants/test';
import { commonStyles } from '@/common/styles/stylesheets';
import { MobxExtLitElement } from '@/generic_libs/components/lit_mobx_ext';
import { reportRenderError } from '@/generic_libs/tools/error_handler';
import { unwrapObservable } from '@/generic_libs/tools/mobx_utils';
import { urlSetSearchQueryParam } from '@/generic_libs/tools/utils';
import { Artifact } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/artifact.pb';

@customElement('text-artifact')
// eslint-disable-next-line @typescript-eslint/no-unused-vars
class TextArtifact extends MobxExtLitElement {
  static get properties() {
    return {
      artifactId: {
        attribute: 'artifact-id',
        type: String,
      },
      invLevel: {
        attribute: 'inv-level',
        type: Boolean,
      },
    };
  }

  private artifacts: Map<string, Artifact> = new Map(); // To store data

  constructor() {
    super();
    window.addEventListener(
      'artifactsReady',
      this._handleArtifactsReady as EventListener,
    );
    makeObservable(this);
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    window.removeEventListener(
      'artifactsReady',
      this._handleArtifactsReady as EventListener,
    );
  }

  private _handleArtifactsReady = (
    event: CustomEvent<Map<string, Artifact>>,
  ) => {
    this.artifacts = event.detail;
    this.requestUpdate();
  };

  @observable.ref _artifactId!: string;
  @computed get artifactId() {
    return this._artifactId;
  }
  set artifactId(newVal: string) {
    this._artifactId = newVal;
  }

  @observable.ref _invLevel = false;
  @computed get invLevel() {
    return this._invLevel;
  }
  set invLevel(newVal: boolean) {
    this._invLevel = newVal;
  }

  @computed
  private get fetchUrl(): string {
    const artifact = this.artifacts.get(
      (this.invLevel ? 'inv-level/' : '') + this.artifactId,
    );
    // TODO(crbug/1206109): use permanent raw artifact URL.
    return artifact ? artifact.fetchUrl : '';
  }

  @computed
  private get content$(): IPromiseBasedObservable<string> {
    if (!this.fetchUrl) {
      return fromPromise(Promise.race([]));
    }
    return fromPromise(
      fetch(
        urlSetSearchQueryParam(this.fetchUrl, 'n', ARTIFACT_LENGTH_LIMIT),
      ).then((res) => res.text()),
    );
  }

  @computed
  private get content() {
    return unwrapObservable(this.content$, null);
  }

  protected render = reportRenderError(this, () => {
    const label = this._invLevel ? 'Inv-level artifact' : 'Artifact';
    if (this.artifacts.size > 0 && this.fetchUrl === '') {
      return html`<div>${label}: <i>${this.artifactId}</i> not found.</div>`;
    }

    if (this.content === null) {
      return html`<div id="load">
        Loading <milo-dot-spinner></milo-dot-spinner>
      </div>`;
    }

    if (this.content === '') {
      return html`<div>${label}: <i>${this.artifactId}</i> is empty.</div>`;
    }

    return html`<pre class="info-block">${this.content}</pre>`;
  });

  static styles = [
    commonStyles,
    css`
      #load {
        color: var(--active-text-color);
      }
      pre {
        margin: 0;
        font-size: 12px;
        white-space: pre-wrap;
        overflow-wrap: anywhere;
      }
      .info-block {
        background-color: var(--block-background-color);
        padding: 5px;
      }
    `,
  ];
}
