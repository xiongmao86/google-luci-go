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

import { DateTime } from 'luxon';

import {
  ArtifactContentMatcher,
  IDMatcher,
} from '@/proto/go.chromium.org/luci/resultdb/proto/v1/resultdb.pb';
export interface FormData {
  testIDStr: string;
  isTestIDStrPrefix: boolean;
  artifactIDStr: string;
  isArtifactIDStrPrefix: boolean;
  searchStr: string;
  isSearchStrRegex: boolean;
  startTime: DateTime | null;
  endTime: DateTime | null;
}

export const FormData = {
  getSearchString(form: FormData): ArtifactContentMatcher | undefined {
    return form.searchStr === ''
      ? undefined
      : form.isSearchStrRegex
        ? { regexContain: form.searchStr }
        : { exactContain: form.searchStr };
  },

  getTestIDMatcher(form: FormData): IDMatcher | undefined {
    return form.testIDStr === ''
      ? undefined
      : form.isTestIDStrPrefix
        ? { hasPrefix: form.testIDStr }
        : { exactEqual: form.testIDStr };
  },

  getArtifactIDMatcher(form: FormData): IDMatcher | undefined {
    return form.artifactIDStr === ''
      ? undefined
      : form.isArtifactIDStrPrefix
        ? { hasPrefix: form.artifactIDStr }
        : { exactEqual: form.artifactIDStr };
  },
  // Validate the form.
  // Form passes this validation does NOT guarantee to be a valid
  // log search request. Backend does a more comprehensive validation.
  validate(form: FormData): string | null {
    // Validate date time.
    if (!form.startTime || !form.endTime) {
      return 'start time or end time cannot be null';
    }
    if (form.startTime > form.endTime) {
      return 'start time must be before end time';
    }
    if (form.endTime.diff(form.startTime, ['days']).days > 7) {
      return 'start time should not be more than 7 days older than end time';
    }
    // Validate search string.
    if (form.searchStr === '') {
      return 'search string cannot be empty';
    }
    return null;
  },
};
