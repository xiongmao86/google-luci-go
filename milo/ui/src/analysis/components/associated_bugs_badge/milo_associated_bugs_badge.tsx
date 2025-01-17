import createCache, { EmotionCache } from '@emotion/cache';
import { customElement } from 'lit/decorators.js';

import { OutputClusterEntry } from '@/analysis/types';
import { ReactLitElement } from '@/generic_libs/components/react_lit_element';

import {
  AssociatedBugsBadge,
  AssociatedBugsBadgeProps,
} from './associated_bugs_badge';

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
