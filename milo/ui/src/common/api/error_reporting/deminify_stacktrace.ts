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

import {
  ASTCache,
  findEnclosingFunctionName,
  getSourceMapUrl,
  trimLeadingParents,
  ANONYMOUS_CALLABLE,
} from './utils';

// Cache promises to prevent race conditions and re-fetching.
const sourceMapConsumerCache = new Map<
  string,
  Promise<SourceMapConsumer | null>
>();

/**
 * Fetches, parses, and caches a source map for a given script URL.
 * @param url - The URL of the minified JavaScript file.
 * @returns A `SourceMapConsumer` instance if successful, otherwise `null`.
 */
async function getSourceMapConsumer(
  url: string | undefined,
): Promise<SourceMapConsumer | null> {
  if (!url) return null;

  // Return the cached promise if it exists.
  if (sourceMapConsumerCache.has(url)) {
    return sourceMapConsumerCache.get(url)!;
  }

  // Create a new promise, cache it immediately, and then return it.
  const promise = (async () => {
    try {
      const sourceMapUrl = getSourceMapUrl(url);
      const response = await fetch(sourceMapUrl);
      if (!response.ok) {
        throw new Error(`Failed to fetch source map: ${response.statusText}`);
      }

      const sourceMapJson = await response.json();
      return await new SourceMapConsumer(sourceMapJson);
    } catch (error) {
      // By returning null, we ensure that failed requests aren't retried constantly.
      return null;
    }
  })();

  sourceMapConsumerCache.set(url, promise);
  return promise;
}

async function processFrame(
  frame: StackFrame,
  consumerPromise: Promise<SourceMapConsumer | null> | undefined,
  astCache: ASTCache,
): Promise<string> {
  let consumer: SourceMapConsumer | null = null;

  if (!frame.lineNumber || !frame.columnNumber) {
    return `    at ${frame.toString()}`;
  }

  if (consumerPromise) {
    consumer = await consumerPromise;
  }

  if (!consumer) {
    return `    at ${frame.toString()}`;
  }

  const originalPos = consumer.originalPositionFor({
    line: frame.lineNumber,
    column: frame.columnNumber,
  });

  if (!originalPos.source || !originalPos.line || !originalPos.column) {
    return `    at ${frame.toString()}`;
  }

  // The parsed column is always one less
  // than the one that the browser DevTools finds.
  // I guess the lib treats it as 0-based.
  originalPos.column++;

  const ast = astCache.get(originalPos.source, consumer);
  if (ast) {
    // originalPositionFor parses the original position really good,
    // but it struggles with the enclosing function names.
    originalPos.name = findEnclosingFunctionName(
      ast,
      originalPos.line,
      originalPos.column,
    );
  }

  const name = originalPos.name || frame.functionName || ANONYMOUS_CALLABLE;
  return `    at ${name} (${trimLeadingParents(originalPos.source)}:${originalPos.line}:${originalPos.column})`;
}

/**
 * Takes a minified Error object and attempts to translate its stack trace
 * to the original source code positions using source maps.
 * @param {Error} error - The minified Error object.
 * @returns A string representing the un-minified error message and stack trace.
 */
export async function unminifyError(error: Error): Promise<string> {
  if (!error || !error.stack) return error?.message;

  // eslint-disable-next-line import/no-named-as-default-member
  const stackFrames = ErrorStackParser.parse(error);

  // Create a map to hold the consumer promises, ensuring each is fetched only once.
  const consumerPromises = new Map<string, Promise<SourceMapConsumer | null>>();
  for (const frame of stackFrames) {
    if (frame.fileName && !consumerPromises.has(frame.fileName)) {
      consumerPromises.set(
        frame.fileName,
        getSourceMapConsumer(frame.fileName),
      );
    }
  }

  const astCache = new ASTCache();

  const unminifiedLines = await Promise.all(
    stackFrames.map((frame) =>
      processFrame(frame, consumerPromises.get(frame.fileName || ''), astCache),
    ),
  );

  return `[Host: ${window.location.hostname}]\nError: ${error.message}\n${unminifiedLines.join('\n')}`;
}
