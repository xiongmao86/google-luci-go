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

import { unminifyError } from './unminify_stackframe';

// Mock global fetch. This is the only dependency that should be mocked.
global.fetch = jest.fn();

describe('unminifyError', () => {
  beforeEach(() => {
    // Reset modules to clear the module-level sourceMapConsumerCache between tests.
    // This is crucial for testing the caching mechanism.
    jest.resetModules();
    // Clear mock history between tests.
    (fetch as jest.Mock).mockClear();
  });

  // A sample source map for testing.
  const MOCK_SOURCE_MAP = {
    version: 3,
    file: 'not_found_page.js',
    sources: ['../../../src/core/pages/not_found_page.tsx'],
    sourcesContent: [
      '// Copyright 2023 The LUCI Authors.\n//\n// Licensed under the Apache License, Version 2.0 (the "License");\n// you may not use this file except in compliance with the License.\n// You may obtain a copy of the License at\n//\n//      http://www.apache.org/licenses/LICENSE-2.0\n//\n// Unless required by applicable law or agreed to in writing, software\n// distributed under the License is distributed on an "AS IS" BASIS,\n// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.\n// See the License for the specific language governing permissions and\n// limitations under the License.\n\nexport function NotFoundPage() {\n  return (\n    <div css={{ margin: \'8px 16px\' }}>\n      We couldn&apos;t find the page you were looking for.\n    </div>\n  );\n}\n\nexport function Component() {\n  return <NotFoundPage />;\n}\n',
    ],
    names: ['NotFoundPage', 'jsx', 'margin', 'Component'],
    mappings:
      '6DAcO,SAASA,GAAe,CAC7B,OACEC,EAAC,OAAI,IAAK,CAAEC,OAAQ,UAAA,EAAa,SAAA,kDAEjC,CAEJ,CAEO,SAASC,GAAY,CAC1B,SAAQH,EAAA,EAAY,CACtB',
  };

  it('should unminify a stack trace successfully', async () => {
    const mockError = new Error('Test error');
    mockError.stack =
      'Error: Test error\n    at n (http://localhost:8080/not_found_page.min.js:1:90)';

    (fetch as jest.Mock).mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve(MOCK_SOURCE_MAP),
    });

    const unminified = await unminifyError(mockError);

    expect(fetch).toHaveBeenCalledWith(
      'http://localhost:8080/not_found_page.min.js.map',
    );
    expect(unminified).toContain('Error: Test error');
    expect(unminified).toContain('[Host: localhost]');
    expect(unminified).toContain(
      'at n (src/core/pages/not_found_page.tsx:17:6)',
    );
  });
});
