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

import { useEffect, useState } from 'react';

type SetItemValueFunction = (itemValue: string) => void;

/**
 * Hook to handle local storage items.
 *
 * Note: There is no easy way to listen to updates
 * on the local storage from a react component, so you still need
 * a React state to monitor updates.
 *
 */
export const useLocalStorageItem = (
  itemKey: string,
  defaultValue?: string
): [string | null, SetItemValueFunction] => {
  let currentValue = localStorage.getItem(itemKey);
  if (currentValue === null && defaultValue) {
    currentValue = defaultValue;
    localStorage.setItem(itemKey, currentValue);
  }
  const [value, setValue] = useState(currentValue);

  // Handle unmounting/remounting of the hook,
  // which reads values from the storage.
  useEffect(() => {
    setValue(currentValue);
  }, [currentValue]);

  const setStorageValue = (val: string) => {
    localStorage.setItem(itemKey, val);
    return val;
  };
  return [value, setStorageValue];
};
