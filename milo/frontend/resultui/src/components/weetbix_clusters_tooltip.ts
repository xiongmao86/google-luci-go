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
import { MobxLitElement } from '@adobe/lit-mobx';
import { css, customElement } from 'lit-element';
import { html } from 'lit-html';
import { observable } from 'mobx';

import { Cluster, ClusterId } from '../services/weetbix';
import commonStyle from '../styles/common_style.css';

@customElement('milo-weetbix-clusters-tooltip')
export class WeetbixClustersTooltipElement extends MobxLitElement {
  @observable.ref project!: string;
  @observable.ref clusters!: readonly Cluster[];

  private makeRuleLink(ruleId: string) {
    return `https://${CONFIGS.WEETBIX.HOST}/p/${this.project}/rules/${ruleId}`;
  }

  private makeClusterLink(clusterId: ClusterId) {
    return `https://${CONFIGS.WEETBIX.HOST}/p/${this.project}/clusters/${clusterId.algorithm}/${clusterId.id}`;
  }

  protected render() {
    const bugClusters: Cluster[] = [];
    const nonBugClusters: Cluster[] = [];
    for (const cluster of this.clusters) {
      if (cluster.bug) {
        bugClusters.push(cluster);
      } else {
        nonBugClusters.push(cluster);
      }
    }

    return html`
      <table style="padding: 5px;">
        <tbody>
          <tr>
            <td colspan="2">This test failure is similar to other failures previously observed by Weetbix</td>
          </tr>
          ${bugClusters.length
            ? html`
                <tr>
                  <td colspan="2"><hr /></td>
                </tr>
              `
            : ''}
          ${bugClusters.map(
            (c) =>
              html`
                <tr class="row">
                  <td title="associate bug"><a href=${c.bug!.url}>${c.bug!.linkText}</a></td>
                  <td title="recent similar failures associated with the bug">
                    <a href=${this.makeRuleLink(c.clusterId.id)}>Failures</a>
                  </td>
                </tr>
              `
          )}
          ${nonBugClusters.length
            ? html`
                <tr>
                  <td colspan="2"><hr /></td>
                </tr>
              `
            : ''}
          ${nonBugClusters.map(
            (c) => html`
              <tr class="row">
                <td title="the algorithm used to group failures together">By ${c.clusterId.algorithm}</td>
                <td title="recent similar failures detected by the algorithm">
                  <a href=${this.makeClusterLink(c.clusterId)}>Failures</a>
                </td>
              </tr>
            `
          )}
        </tbody>
      </table>
    `;
  }

  static styles = [
    commonStyle,
    css`
      :host {
        display: block;
        width: 300px;
      }

      table {
        width: 100%;
      }

      tr > td:first-child {
        width: 100%;
      }
    `,
  ];
}
