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

import { TraceMap, originalPositionFor } from '@jridgewell/trace-mapping';
import ErrorStackParser from 'error-stack-parser';

// Cache consumers to avoid re-fetching and re-parsing the same file
const traceMapCache = new Map();

async function getTraceMap(url: string | undefined) {
  if (!url) return null;

  if (traceMapCache.has(url)) {
    return traceMapCache.get(url);
  }

  try {
    const sourceMapUrl = `${url}.map`;
    const response = await fetch(sourceMapUrl);
    if (!response.ok)
      throw new Error(`Failed to fetch source map: ${response.statusText}`);

    const sourceMapJson = await response.json();
    const traceMap = new TraceMap(sourceMapJson);
    traceMapCache.set(url, traceMap);
    return traceMap;
  } catch (error) {
    traceMapCache.set(url, null); // Cache failure to avoid retries
    return null;
  }
}

function trim_leading_parents(path: string) {
  return path.replace(/^(\.\.\/)+/, '');
}

export async function unminifyError(error: Error) {
  if (!error || !error.stack) return error?.message;

  // eslint-disable-next-line import/no-named-as-default-member
  const stackFrames = ErrorStackParser.parse(error);
  const unminified = [];

  for (const frame of stackFrames) {
    const { fileName, lineNumber, columnNumber, functionName } = frame;
    const traceMap = await getTraceMap(fileName);

    if (traceMap && lineNumber && columnNumber) {
      const pos = originalPositionFor(traceMap, {
        line: lineNumber,
        column: columnNumber,
      });

      if (pos.source) {
        // Use the parsed functionName and the de-minified position
        const name = functionName || pos.name || 'anonymous';
        unminified.push(
          `    at ${name} (${trim_leading_parents(pos.source)}:${pos.line}:${pos.column})`,
        );
      } else {
        unminified.push(`    at ${frame.toString()}`); // Fallback
      }
    } else {
      unminified.push(`    at ${frame.toString()}`); // Fallback
    }
  }

  return `${error.message}\n${unminified.join('\n')}`;
}
