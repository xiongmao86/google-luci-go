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
import { styled } from '@mui/material';
import { customElement } from 'lit/decorators.js';

import { getUniqueBugs } from '@/analysis/tools/cluster_utils';
import { OutputClusterEntry } from '@/analysis/types';
import { BugCard } from '@/common/components/bug_card';
import { HtmlTooltip } from '@/common/components/html_tooltip';
import { ReactLitElement } from '@/generic_libs/components/react_lit_element';

const Badge = styled('span')`
  margin: 0;
  background-color: #b7b7b7;
  width: 100%;
  box-sizing: border-box;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: middle;
  color: white;
  padding: 0.25em 0.4em;
  font-size: 75%;
  font-weight: 700;
  line-height: 16px;
  text-align: center;
  white-space: nowrap;
  border-radius: 0.25rem;
`;

export interface AssociatedBugsBadgeProps {
  readonly project: string;
  readonly clusters: readonly OutputClusterEntry[];
  readonly cache?: EmotionCache;
}

export function AssociatedBugsBadge({
  project,
  clusters,
  cache = createCache({
    key: 'milo-associated-bugs-badge-react',
    container: document.body,
  }),
}: AssociatedBugsBadgeProps) {
  const uniqueBugs = getUniqueBugs(
    clusters.flatMap((c) => (c.bug ? [c.bug] : [])),
  );
  if (!uniqueBugs.length) {
    return <></>;
  }

  return (
    <>
      {uniqueBugs.map((b) => (
        <HtmlTooltip
          key={b.id}
          title={
            <BugCard
              bugId={b.id}
              project={project}
              clusterId={clusters.find((c) => c.bug?.id === b.id)?.clusterId}
            />
          }
        >
          <span>
            <CacheProvider value={cache}>
              <Badge data-testid="associated-bugs-badge">{b.linkText}</Badge>
            </CacheProvider>
          </span>
        </HtmlTooltip>
      ))}
    </>
  );
}

@customElement('milo-associated-bugs-badge') // Choose a custom element name
export class MiloAssociatedBugsBadge extends ReactLitElement {
  static get properties() {
    return {
      project: { type: String },
      clusters: { type: Array },
    };
  }

  private _project = '';
  get project() {
    return this._project;
  }
  set project(newVal: string) {
    if (this._project === newVal) {
      return;
    }
    const oldVal = this._project;
    this._project = newVal;
    this.requestUpdate('project', oldVal);
  }

  private _clusters: OutputClusterEntry[] = [];
  get clusters() {
    return this._clusters;
  }
  set clusters(newVal: OutputClusterEntry[]) {
    if (this._clusters === newVal) {
      return;
    }
    const oldVal = this._clusters;
    this._clusters = newVal;
    this.requestUpdate('clusters', oldVal);
  }

  private cache: EmotionCache | undefined = undefined;

  renderReact() {
    if (!this.cache) {
      this.cache = createCache({
        key: 'milo-associated-bugs-badge',
        container: this,
      });
    }

    return (
      <AssociatedBugsBadge
        project={this.project}
        clusters={this.clusters}
        cache={this.cache}
      />
    );
  }
}

declare global {
  // eslint-disable-next-line @typescript-eslint/no-namespace
  namespace JSX {
    interface IntrinsicElements {
      'milo-associated-bugs-badge': AssociatedBugsBadgeProps;
    }
  }
}
