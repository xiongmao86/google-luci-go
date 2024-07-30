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

// DeduplicateArray deduplicate an array of objects based on a specified key.
export const deduplicateArray = <T>(
  arr: T[],
  keySelector: (obj: T) => string | number,
): T[] => {
  const added = new Set<string | number>();

  return arr.reduce((result: T[], obj: T) => {
    const key = keySelector(obj);
    if (!added.has(key)) {
      added.add(key);
      result.push(obj);
    }
    return result;
  }, []);
};
