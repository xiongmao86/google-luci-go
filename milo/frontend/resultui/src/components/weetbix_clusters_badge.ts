// Copyright 2022 The LUCI Authors.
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

import '@material/mwc-menu';
import { css, customElement } from 'lit-element';
import { html, render } from 'lit-html';
import { computed, observable, reaction } from 'mobx';

import './weetbix_clusters_tooltip';
import { AssociatedBug, Cluster } from '../services/weetbix';
import commonStyle from '../styles/common_style.css';
import { MiloBaseElement } from './milo_base';
import { HideTooltipEventDetail, ShowTooltipEventDetail } from './tooltip';

@customElement('milo-weetbix-clusters-badge')
export class WeetbixClustersBadgeElement extends MiloBaseElement {
  @observable.ref project!: string;
  @observable.ref clusters!: readonly Cluster[];

  /**
   * Unique bugs in the provided clusters.
   */
  @computed.struct private get uniqueBugs(): readonly AssociatedBug[] {
    const uniqueBugs: AssociatedBug[] = [];
    const seen = new Set<string>();
    for (const cluster of this.clusters) {
      if (!cluster.bug) {
        continue;
      }
      if (seen.has(cluster.bug.url)) {
        continue;
      }
      seen.add(cluster.bug.url);
      uniqueBugs.push(cluster.bug);
    }
    return uniqueBugs;
  }

  connectedCallback() {
    super.connectedCallback();
    this.addDisposer(
      reaction(
        () => this.uniqueBugs.length > 0,
        (hasBug) => this.style.setProperty('display', hasBug ? 'inline-block' : 'none'),
        { fireImmediately: true }
      )
    );
  }

  private renderTooltip() {
    return html`
      <milo-weetbix-clusters-tooltip
        .project=${this.project}
        .clusters=${this.clusters}
      ></milo-weetbix-clusters-tooltip>
    `;
  }

  onmouseover = (e: MouseEvent) => {
    const tooltip = document.createElement('div');
    render(this.renderTooltip(), tooltip);

    window.dispatchEvent(
      new CustomEvent<ShowTooltipEventDetail>('show-tooltip', {
        detail: {
          tooltip,
          targetRect: (e.target as HTMLElement).getBoundingClientRect(),
          gapSize: 2,
        },
      })
    );
  };

  onmouseout = () => {
    window.dispatchEvent(new CustomEvent<HideTooltipEventDetail>('hide-tooltip', { detail: { delay: 50 } }));
  };

  protected render() {
    return this.uniqueBugs.map((b) => b.linkText).join(', ');
  }

  static styles = [
    commonStyle,
    css`
      :host {
        display: inline-block;
        padding: 0.25em 0.4em;
        font-size: 75%;
        font-weight: 700;
        line-height: 13px;
        text-align: center;
        white-space: nowrap;
        vertical-align: bottom;
        border-radius: 0.25rem;
        margin: 3px;
        background-color: #b7b7b7;
        width: auto;
        color: white;
      }
    `,
  ];
}
