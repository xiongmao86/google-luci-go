import { customElement } from 'lit/decorators.js';

import { ReactLitElement } from '@/generic_libs/components/react_lit_element';

import { BugCard, BugCardProps } from './bug_card';

@customElement('milo-bug-card')
export class MiloBugCard extends ReactLitElement {
  static get properties() {
    return {
      bugId: { type: String },
    };
  }

  private _bugId = '';
  get bugId() {
    return this._bugId;
  }
  set bugId(newVal: string) {
    if (this._bugId === newVal) {
      return;
    }
    const oldVal = this._bugId;
    this._bugId = newVal;
    this.requestUpdate('bugId', oldVal);
  }

  renderReact() {
    return <BugCard bugId={this.bugId} />;
  }
}

declare global {
  // eslint-disable-next-line @typescript-eslint/no-namespace
  namespace JSX {
    interface IntrinsicElements {
      'milo-bug-card': BugCardProps;
    }
  }
}
