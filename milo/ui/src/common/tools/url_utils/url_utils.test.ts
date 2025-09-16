// Copyright 2023 The LUCI Authors.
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

import {
  generateTestInvestigateUrl,
  getBuilderURLPath,
  getSwarmingBotListURL,
  getTestHistoryURLPath,
  setSingleQueryParam,
} from './url_utils';

describe('getBuilderURLPath', () => {
  test('should encode the builder', () => {
    const url = getBuilderURLPath({
      project: 'testproject',
      bucket: 'testbucket',
      builder: 'test builder',
    });
    expect(url).toStrictEqual(
      '/ui/p/testproject/builders/testbucket/test%20builder',
    );
  });
});

describe('getTestHisotryURLPath', () => {
  test('should encode the test ID', () => {
    const url = getTestHistoryURLPath('testproject', 'test/id');
    expect(url).toStrictEqual('/ui/test/testproject/test%2Fid');
  });
});

describe('getSwarmingBotListURL', () => {
  test('should support multiple dimensions', () => {
    const url = getSwarmingBotListURL('chromium-swarm-dev.appspot.com', [
      'cpu:x86-64',
      'os:Windows-11',
    ]);
    expect(url).toStrictEqual(
      'https://chromium-swarm-dev.appspot.com/botlist?f=cpu%3Ax86-64&f=os%3AWindows-11',
    );
  });
});

describe('setSingleQueryParam', () => {
  it('should set parameter string value', () => {
    const parameterString = 'a=b&c=d';
    const updatedParams = setSingleQueryParam(parameterString, 'e', 'f');
    expect(updatedParams.toString()).toEqual('a=b&c=d&e=f');
  });

  it('should update parameter string value', () => {
    const parameterString = 'a=b&c=d';
    const updatedParams = setSingleQueryParam(parameterString, 'a', 'f');
    expect(updatedParams.toString()).toEqual('a=f&c=d');
  });
});

describe('generateTestInvestigateUrl', () => {
  it('should convert a basic legacy URL', () => {
    const oldUrl = '/ui/invocations/inv123/tests/test.name.basic/variants/abc';
    const newUrl =
      '/ui/test-investigate/invocation/inv123/module/legacy/scheme/legacy/variant/abc/case/test.name.basic?invMode=legacy';
    expect(generateTestInvestigateUrl(oldUrl)).toBe(newUrl);
  });

  it('should preserve URL-encoded characters in the testId', () => {
    const oldUrl =
      '/ui/invocations/inv-xyz/tests/test.suite%2Ftest.name/variants/def';
    const newUrl =
      '/ui/test-investigate/invocation/inv-xyz/module/legacy/scheme/legacy/variant/def/case/test.suite%2Ftest.name?invMode=legacy';
    expect(generateTestInvestigateUrl(oldUrl)).toBe(newUrl);
  });

  it('should append invMode=legacy to a URL with existing query params', () => {
    const oldUrl =
      '/ui/invocations/inv123/tests/test.name/variants/abc?foo=bar&baz=qux';
    const newUrl =
      '/ui/test-investigate/invocation/inv123/module/legacy/scheme/legacy/variant/abc/case/test.name?invMode=legacy&foo=bar&baz=qux';
    expect(generateTestInvestigateUrl(oldUrl)).toBe(newUrl);
  });

  it('should preserve the URL hash', () => {
    const oldUrl =
      '/ui/invocations/inv123/tests/test.name/variants/abc#my-hash';
    const newUrl =
      '/ui/test-investigate/invocation/inv123/module/legacy/scheme/legacy/variant/abc/case/test.name?invMode=legacy#my-hash';
    expect(generateTestInvestigateUrl(oldUrl)).toBe(newUrl);
  });

  it('should preserve both query params and hash', () => {
    const oldUrl =
      '/ui/invocations/inv123/tests/test.name/variants/abc?foo=bar#my-hash';
    const newUrl =
      '/ui/test-investigate/invocation/inv123/module/legacy/scheme/legacy/variant/abc/case/test.name?invMode=legacy&foo=bar#my-hash';
    expect(generateTestInvestigateUrl(oldUrl)).toBe(newUrl);
  });

  it('should return the original URL if it does not match', () => {
    const oldUrl = '/ui/p/chromium/builds/b12345';
    expect(generateTestInvestigateUrl(oldUrl)).toBe(oldUrl);
  });

  it('should not match an incomplete legacy URL', () => {
    const oldUrl = '/ui/invocations/inv123/tests/test.name';
    expect(generateTestInvestigateUrl(oldUrl)).toBe(oldUrl);
  });
});
