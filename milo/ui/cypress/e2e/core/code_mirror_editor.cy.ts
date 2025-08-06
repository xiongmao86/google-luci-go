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

/// <reference types="cypress" />

describe('CodeMirrorEditor', () => {
  it('should be visible and have the correct styles', () => {
    cy.visit('/ui/p/chromium/builders/ci/win-angle-deve/123');
    cy.get('milo-code-mirror-editor')
      .should('be.visible')
      .and((editor) => {
        const computedStyle = window.getComputedStyle(editor[0]);
        expect(computedStyle.getPropertyValue('border-radius')).to.equal('4px');
        expect(computedStyle.getPropertyValue('border')).to.equal(
          '1px solid var(--divider-color)',
        );
      });
  });
});
