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

import { useCallback } from 'react';

import { useAuthState } from '@/common/components/auth_state_provider';

import { useContentGroup } from './content_group';

declare global {
  interface Window {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    gtag?: (...args: any[]) => void;
  }
}

/**
 * The payload for a custom Google Analytics 4 event.
 * Allows for any number of custom parameters.
 */
export interface EventPayload {
  /**
   * The name of the event. This should be a descriptive, snake_case string.
   * e.g. 'button_click', 'select_item', 'form_submission'
   */
  action: string;

  /**
   * Any other custom parameters to be sent with the event.
   * e.g. { page_title: 'Home', item_id: 123, is_successful: true }
   */
  [key: string]: string | undefined;
}

/**
 * A hook that provides a function to track a custom Google Analytics 4 event.
 *
 * It automatically includes a 'category' parameter based on the surrounding
 * `<ContentGroup />` and allows for any other custom parameters to be passed in
 * the payload.
 *
 * NOTE: For any custom parameters to be usable in standard GA4 reports,
 * they must be registered as "Custom Dimensions" or "Custom Metrics" in the
 * GA4 UI under Admin > Custom definitions.
 */
export function useGoogleAnalytics() {
  const contentGroup = useContentGroup();
  const { email } = useAuthState();

  const trackEvent = useCallback(
    (payload: EventPayload) => {
      if (!window.gtag) {
        // eslint-disable-next-line no-console
        console.warn(
          'Google Analytics not initialized. `trackEvent` was called but did nothing.',
          payload,
        );
        return;
      }

      // The 'action' property is the event name and not a parameter.
      // We destructure it from the rest of the payload, which contains the custom parameters.
      const { action, ...customParams } = payload;

      if (!action || typeof action !== 'string') {
        // eslint-disable-next-line no-console
        console.warn(
          'GA Event Skipped: Invalid or missing `action` in payload.',
          payload,
        );
        return;
      }

      // Combine automatically-added parameters with the custom ones provided by the caller.
      const eventParams: {
        [key: string]: string | undefined;
      } = {
        // Spread all custom parameters from the payload first.
        ...customParams,
        // Add or overwrite the 'category' parameter automatically.
        category: contentGroup,
      };

      // The `user_id` is a special, persistent property.
      // It's best set via the 'config' command, but can be added here.
      if (email?.endsWith('@google.com')) {
        eventParams.user_id = email.replace('@google.com', '');
      }

      window.gtag('event', action, eventParams);
    },
    [contentGroup, email],
  );

  return { trackEvent };
}
