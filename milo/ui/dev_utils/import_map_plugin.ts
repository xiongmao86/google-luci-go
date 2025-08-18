// Copyright 2024 The LUCI Authors.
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

import { createHash } from 'crypto';
import path from 'path';

import { OutputAsset, OutputChunk } from 'rollup';
import { Plugin } from 'vite';

export function isChunk(
  chunk: OutputAsset | OutputChunk,
): chunk is OutputChunk {
  return chunk.type === 'chunk';
}

function calculateHash(data: string): string {
  return createHash('md5').update(data).digest('hex').slice(0, 8);
}

/**
 * A Vite plugin that uses the import map to support adding hashes to the
 * generated files without adding hashes to the import statements. As a result,
 * updating a single file won't trigger cascading hash updates and therefore
 * cascading cache invalidation.
 *
 * TODO: As of 2025-01-09, there's at least one case where updating a small
 * number of files will trigger mass cache invalidation. Certain changes can
 * change symbol assignment after minification in most (all?) files causing a
 * wide spread cache invalidation. The exact trigger is unknown.
 *
 * Add the [hash] to the filenames after the build time, so we have initial
 * file names in the imports. This way we can leverage the importmaps and
 * prevent cascading hash updates.
 */
export function importMapPlugin(): Plugin {
  let base = '';
  const importMap: Record<string, string> = {};
  return {
    name: 'luci-ui-import-map',
    configResolved(config) {
      base = config.base;
    },
    generateBundle(_opts, bundle) {
      for (const chunk of Object.values(bundle).filter(isChunk)) {
        const hash = calculateHash(chunk.code);
        const newFileName = chunk.fileName.replace('.js', `-${hash}.js`);

        const mapFileName = `${chunk.fileName}.map`;
        const sourceMapAsset = bundle[mapFileName];
        // If the sourcemap exists adjust also it's filename
        if (sourceMapAsset) {
          const newMapFileName = `${newFileName}.map`;

          // Manually update the sourceMappingURL comment in the JS code
          chunk.code = chunk.code.replace(
            `//# sourceMappingURL=${path.basename(mapFileName)}`,
            `//# sourceMappingURL=${path.basename(newMapFileName)}`,
          );

          sourceMapAsset.fileName = newMapFileName;

          bundle[newMapFileName] = sourceMapAsset;
          delete bundle[mapFileName];
        }

        importMap[path.join(base, chunk.fileName)] = path.join(
          base,
          newFileName,
        );

        chunk.fileName = newFileName;
      }
    },
    transformIndexHtml: (html) => {
      return {
        html,
        tags: [
          {
            tag: 'script',
            attrs: {
              type: 'importmap',
            },
            children: `\n${JSON.stringify({ imports: importMap }, undefined, 2)}\n`,
            injectTo: 'head-prepend',
          },
        ],
      };
    },
  };
}
