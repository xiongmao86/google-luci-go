// Copyright 2020 The LUCI Authors.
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

import '@material/mwc-icon';
import { MobxLitElement } from '@adobe/lit-mobx';
import { css, customElement } from 'lit-element';
import { DateTime } from 'luxon';
import { html, render } from 'lit-html';
import { styleMap } from 'lit-html/directives/style-map';
import { autorun, computed, makeObservable, observable } from 'mobx';

import { consumeInvocationState, InvocationState } from '../../context/invocation_state';
import { consumer } from '../../libs/context';
import { consumeStore, StoreInstance } from '../../store';
import commonStyle from '../../styles/common_style.css';
import { Invocation } from '../../services/resultdb';
import {
  axisBottom,
  axisLeft,
  axisTop,
  BaseType,
  scaleLinear,
  scaleTime,
  select as d3Select,
  Selection,
  timeMillisecond,
} from 'd3';
import { roundDown } from '../../libs/utils';
import { PREDEFINED_TIME_INTERVALS } from '../../libs/constants';
import { displayDuration, NUMERIC_TIME_FORMAT } from '../../libs/time_utils';
import { enumerate } from '../../libs/iter_utils';
import { HideTooltipEventDetail, ShowTooltipEventDetail } from '../../components/tooltip';

function stripInvocationPrefix(invocationName: string): string {
  return invocationName.slice('invocations/'.length);
}

const MARGIN = 20;
const TOP_AXIS_HEIGHT = 35;
const BOTTOM_AXIS_HEIGHT = 25;
const BORDER_SIZE = 1;
const HALF_BORDER_SIZE = BORDER_SIZE / 2;

const ROW_HEIGHT = 30;
const STEP_HEIGHT = 24;
const STEP_MARGIN = (ROW_HEIGHT - STEP_HEIGHT) / 2 - HALF_BORDER_SIZE;
const STEP_EXTRA_WIDTH = 2;

const TEXT_HEIGHT = 10;
const STEP_TEXT_OFFSET = ROW_HEIGHT / 2 + TEXT_HEIGHT / 2;
const TEXT_MARGIN = 10;

const SIDE_PANEL_WIDTH = 400;
const MIN_GRAPH_WIDTH = 500 + SIDE_PANEL_WIDTH;
const SIDE_PANEL_RECT_WIDTH = SIDE_PANEL_WIDTH - STEP_MARGIN * 2 - BORDER_SIZE * 2;
// const STEP_IDENT = 15;

const LIST_ITEM_WIDTH = SIDE_PANEL_RECT_WIDTH - TEXT_MARGIN * 2;
const LIST_ITEM_HEIGHT = 16;
const LIST_ITEM_X_OFFSET = STEP_MARGIN + TEXT_MARGIN + BORDER_SIZE;
const LIST_ITEM_Y_OFFSET = STEP_MARGIN + (STEP_HEIGHT - LIST_ITEM_HEIGHT) / 2;

const V_GRID_LINE_MAX_GAP = 80;

@customElement('milo-invocation-details-tab')
@consumer
export class InvocationDetailsTabElement extends MobxLitElement {
  @observable.ref
  @consumeStore()
  store!: StoreInstance;

  @observable.ref
  @consumeInvocationState()
  invocationState!: InvocationState;

  @computed
  private get hasTags() {
    return (this.invocationState.invocation!.tags || []).length > 0;
  }

  @observable
  private numRequestsCompleted = 0;

  private includedInvocations: { [name: string]: Invocation } = {};
  private timelineUpdateScheduled = false;

  private disposers: Array<() => void> = [];
  constructor() {
    super();
    makeObservable(this);
    this.disposers.push(
      autorun(() => {
        try {
          if (!this.invocationState.invocation || !this.invocationState.invocation.includedInvocations) {
            return;
          }
          for (const invocationName of this.invocationState.invocation!.includedInvocations || []) {
            this.store.services.resultDb?.getInvocation({ name: invocationName }).then(invocation => {
              this.includedInvocations[invocationName] = invocation;
              this.numRequestsCompleted += 1;
              if (!this.timelineUpdateScheduled) {
                this.timelineUpdateScheduled = true;
                requestAnimationFrame(() => this.renderTimeline());
              }
            }).catch((e) => {
              // TODO(mwarton): display the error to the user.
              console.error(e);
            })
          }
        } catch (e) {
          // TODO(mwarton): display the error to the user.
          console.error(e);
        }
      })
    );
    this.disposers.push(autorun(() => this.renderTimeline()));
  }

  /**
   * Perform cleanup.
   * Must be called before the object is GCed.
   */
  dispose() {
    for (const disposer of this.disposers) {
      disposer();
    }
  }

  connectedCallback() {
    super.connectedCallback();
    this.store.setSelectedTabId('invocation-details');

    const syncWidth = () => {
      this.totalWidth = Math.max(window.innerWidth - 2 * MARGIN, MIN_GRAPH_WIDTH);
      this.bodyWidth = this.totalWidth - SIDE_PANEL_WIDTH;
    };
    window.addEventListener('resize', syncWidth);
    this.disposers.push(() => window.removeEventListener('resize', syncWidth));
    syncWidth();
  }

  protected render() {
    const invocation = this.invocationState.invocation;
    if (invocation === null) {
      return html``;
    }
    return html`
      <div>Create Time: ${new Date(invocation.createTime).toLocaleString()}</div>
      <div>Finalize Time: ${new Date(invocation.finalizeTime).toLocaleDateString()}</div>
      <div>Deadline: ${new Date(invocation.deadline).toLocaleDateString()}</div>
      <div style=${styleMap({ display: this.hasTags ? '' : 'none' })}>
        Tags:
        <table id="tag-table" border="0">
          ${invocation.tags?.map(
          (tag) => html`
              <tr>
                <td>${tag.key}:</td>
                <td>${tag.value}</td>
              </tr>
            `
        )}
        </table>
      </div>
      <div id="included-invocations">
        ${invocation.includedInvocations?.length ?
          html`Included Invocations: (loaded ${this.numRequestsCompleted} of ${invocation.includedInvocations?.length})
              <div id="timeline">${this.sidePanelEle}${this.headerEle}${this.bodyEle}${this.footerEle}</div>` :
          'Included Invocations: None'}
      </div>
    `;
  }

  @observable.ref private totalWidth!: number;
  @observable.ref private bodyWidth!: number;

  @observable.ref private headerEle!: HTMLDivElement;
  @observable.ref private footerEle!: HTMLDivElement;
  @observable.ref private sidePanelEle!: HTMLDivElement;
  @observable.ref private bodyEle!: HTMLDivElement;
  private relativeTimeText!: Selection<SVGTextElement, unknown, null, undefined>;


  // Properties shared between render methods.
  private bodyHeight!: number;
  private scaleTime!: d3.ScaleTime<number, number, never>;
  private scaleStep!: d3.ScaleLinear<number, number, never>;
  private timeInterval!: d3.TimeInterval;
  private readonly nowTimestamp = Date.now();
  private readonly now = DateTime.fromMillis(this.nowTimestamp);

  private renderTimeline = () => {
    if (!this.invocationState) {
      return;
    }
    this.timelineUpdateScheduled = false;
    const rootInv = this.invocationState.invocation;
    if (!rootInv) return;
    const invocations = [];
    for (const i of Object.values(this.includedInvocations)) {
      invocations.push(i);
    }
    invocations.sort((a, b) =>
      a.finalizeTime.localeCompare(b.finalizeTime) || a.createTime.localeCompare(b.createTime));

    const startTime = DateTime.fromISO(rootInv.createTime).toMillis();
    const endTime = rootInv.finalizeTime ? DateTime.fromISO(rootInv.finalizeTime).toMillis() : this.nowTimestamp;

    this.bodyHeight = invocations.length * ROW_HEIGHT - BORDER_SIZE;
    const padding = Math.ceil(((endTime - startTime) * STEP_EXTRA_WIDTH) / this.bodyWidth) / 2;

    // Calc attributes shared among components.
    this.scaleTime = scaleTime()
      // Add a bit of padding to ensure everything renders in the viewport.
      .domain([startTime - padding, endTime + padding])
      // Ensure the right border is rendered within the viewport, while the left
      // border overlaps with the right border of the side-panel.
      .range([-HALF_BORDER_SIZE, this.bodyWidth - HALF_BORDER_SIZE]);
    this.scaleStep = scaleLinear()
      .domain([0, invocations.length])
      // Ensure the top and bottom borders are not rendered.
      .range([-HALF_BORDER_SIZE, this.bodyHeight + HALF_BORDER_SIZE]);

    const maxInterval = (endTime - startTime + 2 * padding) / (this.bodyWidth / V_GRID_LINE_MAX_GAP);

    this.timeInterval = timeMillisecond.every(roundDown(maxInterval, PREDEFINED_TIME_INTERVALS))!;

    // Render each component.
    this.renderHeader(rootInv);
    this.renderFooter(rootInv);
    this.renderSidePanel(invocations);
    this.renderBody(rootInv, invocations);
  };

  private renderHeader(rootInv: Invocation) {

    this.headerEle = document.createElement('div');
    const svg = d3Select(this.headerEle)
      .attr('id', 'header')
      .append('svg')
      .attr('viewport', `0 0 ${this.totalWidth} ${TOP_AXIS_HEIGHT}`);

    svg
      .append('text')
      .attr('x', TEXT_MARGIN)
      .attr('y', TOP_AXIS_HEIGHT - TEXT_MARGIN / 2)
      .attr('font-weight', '500')
      .text('Invocation Create Time: ' + DateTime.fromISO(rootInv.createTime!).toFormat(NUMERIC_TIME_FORMAT));

    const headerRootGroup = svg
      .append('g')
      .attr('transform', `translate(${SIDE_PANEL_WIDTH}, ${TOP_AXIS_HEIGHT - HALF_BORDER_SIZE})`);
    const topAxis = axisTop(this.scaleTime).ticks(this.timeInterval);
    headerRootGroup.call(topAxis);

    this.relativeTimeText = headerRootGroup
      .append('text')
      .style('opacity', 0)
      .attr('id', 'relative-time')
      .attr('fill', 'red')
      .attr('y', -TEXT_HEIGHT - TEXT_MARGIN)
      .attr('text-anchor', 'end');

    // Top border for the side panel.
    headerRootGroup.append('line').attr('x1', -SIDE_PANEL_WIDTH).attr('stroke', 'var(--default-text-color)');
  }

  private renderFooter(rootInv: Invocation) {

    this.footerEle = document.createElement('div');
    const svg = d3Select(this.footerEle)
      .attr('id', 'footer')
      .append('svg')
      .attr('viewport', `0 0 ${this.totalWidth} ${BOTTOM_AXIS_HEIGHT}`);

    if (rootInv.finalizeTime) {
      svg
        .append('text')
        .attr('x', TEXT_MARGIN)
        .attr('y', TEXT_HEIGHT + TEXT_MARGIN / 2)
        .attr('font-weight', '500')
        .text('Invocation Finalized Time: ' + DateTime.fromISO(rootInv.finalizeTime).toFormat(NUMERIC_TIME_FORMAT));
    }

    const footerRootGroup = svg.append('g').attr('transform', `translate(${SIDE_PANEL_WIDTH}, ${HALF_BORDER_SIZE})`);
    const bottomAxis = axisBottom(this.scaleTime).ticks(this.timeInterval);
    footerRootGroup.call(bottomAxis);

    // Bottom border for the side panel.
    footerRootGroup.append('line').attr('x1', -SIDE_PANEL_WIDTH).attr('stroke', 'var(--default-text-color)');
  }

  private renderSidePanel(invocations: Invocation[]) {

    this.sidePanelEle = document.createElement('div');
    const svg = d3Select(this.sidePanelEle)
      .style('width', SIDE_PANEL_WIDTH + 'px')
      .style('height', this.bodyHeight + 'px')
      .attr('id', 'side-panel')
      .append('svg')
      .attr('viewport', `0 0 ${SIDE_PANEL_WIDTH} ${this.bodyHeight}`);

    // Grid lines
    const horizontalGridLines = axisLeft(this.scaleStep)
      .ticks(invocations.length)
      .tickFormat(() => '')
      .tickSize(-SIDE_PANEL_WIDTH)
      .tickFormat(() => '');
    svg.append('g').attr('class', 'grid').call(horizontalGridLines);

    for (const [i, inv] of enumerate(invocations)) {
      const invGroup = svg
        .append('g')
        .attr('class', inv.finalizeTime ? 'started' : 'success')
        .attr('transform', `translate(0, ${i * ROW_HEIGHT})`);

      const rect = invGroup
        .append('rect')
        .attr('x', STEP_MARGIN + BORDER_SIZE)
        .attr('y', STEP_MARGIN)
        .attr('width', SIDE_PANEL_RECT_WIDTH)
        .attr('height', STEP_HEIGHT);
      this.installStepInteractionHandlers(rect, inv);

      const listItem = invGroup
        .append('foreignObject')
        .attr('class', 'not-intractable')
        .attr('x', LIST_ITEM_X_OFFSET /*+ inv.depth * STEP_IDENT*/)
        .attr('y', LIST_ITEM_Y_OFFSET)
        .attr('height', STEP_HEIGHT - LIST_ITEM_Y_OFFSET)
        .attr('width', LIST_ITEM_WIDTH);
      // listItem.append('xhtml:span').text(inv.listNumber + ' ');
      const invText = listItem.append('xhtml:span').text(stripInvocationPrefix(inv.name));

      invText.attr('class', 'hyperlink nowrap');
    }

    // Left border.
    svg
      .append('line')
      .attr('x1', HALF_BORDER_SIZE)
      .attr('x2', HALF_BORDER_SIZE)
      .attr('y2', this.bodyHeight)
      .attr('stroke', 'var(--default-text-color)');
    // Right border.
    svg
      .append('line')
      .attr('x1', SIDE_PANEL_WIDTH - HALF_BORDER_SIZE)
      .attr('x2', SIDE_PANEL_WIDTH - HALF_BORDER_SIZE)
      .attr('y2', this.bodyHeight)
      .attr('stroke', 'var(--default-text-color)');
  }

  private renderBody(inv: Invocation, invocations: Invocation[]) {

    this.bodyEle = document.createElement('div');
    const svg = d3Select(this.bodyEle)
      .attr('id', 'body')
      .style('width', this.bodyWidth + 'px')
      .style('height', this.bodyHeight + 'px')
      .append('svg')
      .attr('viewport', `0 0 ${this.bodyWidth} ${this.bodyHeight}`);

    // Grid lines
    const verticalGridLines = axisTop(this.scaleTime)
      .ticks(this.timeInterval)
      .tickSize(-this.bodyHeight)
      .tickFormat(() => '');
    svg.append('g').attr('class', 'grid').call(verticalGridLines);
    const horizontalGridLines = axisLeft(this.scaleStep)
      .ticks(invocations.length)
      .tickFormat(() => '')
      .tickSize(-this.bodyWidth)
      .tickFormat(() => '');
    svg.append('g').attr('class', 'grid').call(horizontalGridLines);

    for (const [i, inv] of enumerate(invocations)) {
      const start = this.scaleTime(inv.createTime?DateTime.fromISO(inv.createTime).toMillis() : this.nowTimestamp);
      const end = this.scaleTime(inv.finalizeTime?DateTime.fromISO(inv.finalizeTime).toMillis() : this.nowTimestamp);

      const invGroup = svg
        .append('g')
        .attr('class', inv.finalizeTime ? 'started' : 'success')
        .attr('transform', `translate(${start}, ${i * ROW_HEIGHT})`);

      // Add extra width so tiny invocations are visible.
      const width = end - start + STEP_EXTRA_WIDTH;

      invGroup
        .append('rect')
        .attr('x', -STEP_EXTRA_WIDTH / 2)
        .attr('y', STEP_MARGIN)
        .attr('width', width)
        .attr('height', STEP_HEIGHT);

      const invText = invGroup
        .append('text')
        .attr('text-anchor', 'start')
        .attr('x', TEXT_MARGIN)
        .attr('y', STEP_TEXT_OFFSET)
        .text(stripInvocationPrefix(inv.name));

      // Wail until the next event cycle so stepText is rendered when we call
      // this.getBBox();
      window.setTimeout(() => {
        const self = this;
        invText.each(function() {
          const textBBox = this.getBBox();
          const x1 = Math.min(textBBox.x, -STEP_EXTRA_WIDTH / 2);
          const x2 = Math.max(textBBox.x + textBBox.width, STEP_MARGIN + width);

          // This makes the step text easier to interact with.
          const eventTargetRect = invGroup
            .append('rect')
            .attr('x', x1)
            .attr('y', STEP_MARGIN)
            .attr('width', x2 - x1)
            .attr('height', STEP_HEIGHT)
            .attr('class', 'invisible');

          self.installStepInteractionHandlers(eventTargetRect, inv);
        });
      }, 10);
    }

    const yRuler = svg
      .append('line')
      .style('opacity', 0)
      .attr('stroke', 'red')
      .attr('pointer-events', 'none')
      .attr('y1', 0)
      .attr('y2', this.bodyHeight);

    let svgBox: DOMRect | null = null;
    svg.on('mouseover', () => {
      this.relativeTimeText.style('opacity', 1);
      yRuler.style('opacity', 1);
    });
    svg.on('mouseout', () => {
      this.relativeTimeText.style('opacity', 0);
      yRuler.style('opacity', 0);
    });
    svg.on('mousemove', (e: MouseEvent) => {
      if (svgBox === null) {
        svgBox = svg.node()!.getBoundingClientRect();
      }
      const x = e.pageX - svgBox.x;

      yRuler.attr('x1', x);
      yRuler.attr('x2', x);

      const time = DateTime.fromJSDate(this.scaleTime.invert(x));
      const duration = time.diff(DateTime.fromISO(inv.createTime!));
      this.relativeTimeText.attr('x', x);
      this.relativeTimeText.text(displayDuration(duration) + ' since invocation start');
    });

    // Right border.
    svg
      .append('line')
      .attr('x1', this.bodyWidth - HALF_BORDER_SIZE)
      .attr('x2', this.bodyWidth - HALF_BORDER_SIZE)
      .attr('y2', this.bodyHeight)
      .attr('stroke', 'var(--default-text-color)');
  }

 /**
   * Installs handlers for interacting with a step object.
   */
  private installStepInteractionHandlers<T extends BaseType>(
    ele: Selection<T, unknown, null, undefined>,
    invocation: Invocation
  ) {
    const url = `/ui/inv/${stripInvocationPrefix(invocation.name)}/invocation-details`;
    if (url) {
      ele.attr('class', ele.attr('class') + ' clickable').on('click', (e: MouseEvent) => {
        e.stopPropagation();
        window.open(url, '_blank');
      });
    }

    ele
      .on('mouseover', (e: MouseEvent) => {
        const tooltip = document.createElement('div');
        render(
          html`
            <table>
              <tr>
                <td colspan="2">Click to open invocation.</td>
              </tr>
              <tr>
                <td>Started:</td>
                <td>
                  ${(invocation.createTime ? DateTime.fromISO(invocation.createTime) : this.now).toFormat(NUMERIC_TIME_FORMAT)}
                  (after ${displayDuration((invocation.createTime ? DateTime.fromISO(invocation.createTime):this.now).diff(DateTime.fromISO(this.invocationState.invocation!.createTime!)))})
                </td>
              </tr>
              <tr>
                <td>Ended:</td>
                <td>${
                  invocation.finalizeTime
                    ? DateTime.fromISO(invocation.finalizeTime).toFormat(NUMERIC_TIME_FORMAT) +
                      ` (after ${displayDuration(DateTime.fromISO(invocation.finalizeTime).diff(DateTime.fromISO(this.invocationState.invocation!.createTime!)))})`
                    : 'N/A'
                }</td>
              </tr>
              <tr>
                <td>Duration:</td>
                <td>${displayDuration((invocation.finalizeTime ? DateTime.fromISO(invocation.finalizeTime):this.now).diff(DateTime.fromISO(invocation.createTime!)))}</td>
              </tr>
            </div>
          `,
          tooltip
        );

        window.dispatchEvent(
          new CustomEvent<ShowTooltipEventDetail>('show-tooltip', {
            detail: {
              tooltip,
              targetRect: (e.target as HTMLElement).getBoundingClientRect(),
              gapSize: 5,
            },
          })
        );
      })
      .on('mouseout', () => {
        window.dispatchEvent(new CustomEvent<HideTooltipEventDetail>('hide-tooltip', { detail: { delay: 0 } }));
      });
  }

  static styles = [
    commonStyle,
    css`
      :host {
        display: block;
        padding: 10px 20px;
      }

      #included-invocations ul {
        list-style-type: none;
        margin-block-start: auto;
        margin-block-end: auto;
        padding-inline-start: 32px;
      }

      #tag-table {
        margin-left: 29px;
      }

      #timeline {
        display: grid;
        grid-template-rows: ${TOP_AXIS_HEIGHT}px 1fr ${BOTTOM_AXIS_HEIGHT}px;
        grid-template-columns: ${SIDE_PANEL_WIDTH}px 1fr;
        grid-template-areas:
          'header header'
          'side-panel body'
          'footer footer';
      }

      #header {
        grid-area: header;
        position: sticky;
        top: 0;
        background: white;
        z-index: 2;
      }

      #footer {
        grid-area: footer;
        position: sticky;
        bottom: 0;
        background: white;
        z-index: 2;
      }

      #side-panel {
        grid-area: side-panel;
        z-index: 1;
        font-weight: 500;
      }

      #body {
        grid-area: body;
      }

      #body path.domain {
        stroke: none;
      }

      svg {
        width: 100%;
        height: 100%;
      }

      text {
        fill: var(--default-text-color);
      }

      #relative-time {
        fill: red;
      }

      .grid line {
        stroke: var(--divider-color);
      }

      .clickable {
        cursor: pointer;
      }
      .not-intractable {
        pointer-events: none;
      }
      .hyperlink {
        text-decoration: underline;
      }
      .nowrap {
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }

      .scheduled > rect {
        stroke: var(--scheduled-color);
        fill: var(--scheduled-bg-color);
      }
      .started > rect {
        stroke: var(--started-color);
        fill: var(--started-bg-color);
      }
      .success > rect {
        stroke: var(--success-color);
        fill: var(--success-bg-color);
      }
      .failure > rect {
        stroke: var(--failure-color);
        fill: var(--failure-bg-color);
      }
      .infra-failure > rect {
        stroke: var(--critical-failure-color);
        fill: var(--critical-failure-bg-color);
      }
      .canceled > rect {
        stroke: var(--canceled-color);
        fill: var(--canceled-bg-color);
      }

      .invisible {
        opacity: 0;
      }
    `,
  ];
}
