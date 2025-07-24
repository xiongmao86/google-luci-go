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

import ErrorStackParser from 'error-stack-parser';
import { SourceMapConsumer } from 'source-map';

// Cache consumers to avoid re-fetching and re-parsing the same file
const sourceMapConsumerCache = new Map();

/**
 * Fetches, parses, and caches a source map for a given script URL.
 * @param url - The URL of the minified JavaScript file.
 * @returns A `SourceMapConsumer` instance if successful, otherwise `null`.
 */
async function getSourceMapConsumer(
  url: string | undefined,
): Promise<SourceMapConsumer | null> {
  if (!url) return null;

  if (sourceMapConsumerCache.has(url)) {
    return sourceMapConsumerCache.get(url);
  }

  try {
    const sourceMapUrl = `${url}.map`;
    const response = await fetch(sourceMapUrl);
    if (!response.ok)
      throw new Error(`Failed to fetch source map: ${response.statusText}`);

    const sourceMapJson = await response.json();
    const consumer = await new SourceMapConsumer(sourceMapJson);
    sourceMapConsumerCache.set(url, consumer);
    return consumer;
  } catch (error) {
    sourceMapConsumerCache.set(url, null); // Cache failure to avoid retries
    return null;
  }
}

function trimLeadingParents(path: string) {
  // Example: '../../src/components/button.js' becomes 'src/components/button.js'
  return path.replace(/^(\.\.\/)+/, '');
}

/**
 * Processes a single parsed stack frame and attempts to map it back to its
 * original source code location using a source map.
 *
 * @param frame - A single stack frame object from `error-stack-parser`.
 * @returns A promise that resolves to a string representing the un-minified
 * stack frame line, or the original line if mapping is not possible.
 */
async function unminifyFrame(
  frame: ErrorStackParser.StackFrame,
): Promise<string> {
  try {
    const consumer = await getSourceMapConsumer(frame.fileName);

    if (consumer && frame.lineNumber && frame.columnNumber) {
      const errorPos = consumer.originalPositionFor({
        line: frame.lineNumber,
        column: frame.columnNumber,
      });

      if (errorPos.source) {
        const name = errorPos.name || frame.functionName || 'anonymous';
        return `    at ${name} (${trimLeadingParents(errorPos.source)}:${errorPos.line}:${errorPos.column})`;
      }
    }
  } catch (err) {
    // Do nothing
  }

  // Fallback for all other cases
  return `    at ${frame.toString()}`;
}

/**
 * Takes a minified Error object and attempts to translate its stack trace
 * to the original source code positions using source maps.
 * @param error - The minified Error object.
 * @returns A string representing the un-minified error message and stack trace.
 */
export async function unminifyError(error: Error): Promise<string> {
  if (!error || !error.stack) return error?.message;

  // eslint-disable-next-line import/no-named-as-default-member
  const stackFrames = ErrorStackParser.parse(error);
  const unminified = await Promise.all(stackFrames.map(unminifyFrame));

  return `${error.message}\n${unminified.join('\n')}`;
}
