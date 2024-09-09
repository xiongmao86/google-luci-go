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

import {
  searchParamUpdater,
  useSyncedSearchParams,
} from '@/generic_libs/hooks/synced_search_params';
import { useAlerts } from '@/monitoring/pages/monitoring_page/context';
import { AlertJson } from '@/monitoring/util/server_json';

const ALERT_FILTER_PARAM = 'q';
const SELECTED_TAB_PARAM = 'alerts_tab';
export const DEFAULT_ALERT_TAB = 'untriaged';

export function useFilterQuery(defaultValue?: string) {
  const [searchParams, setURLSearchParams] = useSyncedSearchParams();
  return [
    searchParams.get(ALERT_FILTER_PARAM) || defaultValue,
    (value: string) => {
      if (value === defaultValue) {
        searchParams.delete(ALERT_FILTER_PARAM);
        setURLSearchParams(searchParams);
      } else {
        setURLSearchParams(searchParamUpdater(ALERT_FILTER_PARAM, value));
      }
    },
  ] as [string, (val: string) => void];
}

export function useSelectedTab() {
  const [searchParams, setURLSearchParams] = useSyncedSearchParams();
  return [
    searchParams.get(SELECTED_TAB_PARAM),
    (value: string) => {
      setURLSearchParams(searchParamUpdater(SELECTED_TAB_PARAM, value));
    },
  ] as [string, (val: string) => void];
}

export function useUnfilteredUncategorizedAlerts() {
  const { alerts } = useAlerts();
  return categorizeAlerts(alerts || []);
}

export function useCategorizedAlerts() {
  const { alerts } = useAlerts();
  const [filter] = useFilterQuery('');
  const filtered = filterAlerts(alerts || [], filter);
  return categorizeAlerts(filtered);
}

interface CategorizedAlerts {
  // Alerts not associated with a bug that have occurred in more than one consecutive build.
  consistentFailures: AlertJson[];
  // Alerts not associated with bugs that have only happened once.
  newFailures: AlertJson[];
  // All the alerts assoctiated with each bug.
  bugAlerts: { [bug: string]: AlertJson[] };
}

// Sort alerts into categories - one for each bug, and the leftovers into
// either consistent (multiple failures) or new (a single failure).
const categorizeAlerts = (alerts: AlertJson[]): CategorizedAlerts => {
  const categories: CategorizedAlerts = {
    consistentFailures: [],
    newFailures: [],
    bugAlerts: {},
  };
  for (const alert of alerts) {
    if (alert.bug) {
      categories.bugAlerts[alert.bug] = categories.bugAlerts[alert.bug] || [];
      categories.bugAlerts[alert.bug].push(alert);
      continue;
    }
    const builder = alert.extension?.builders?.[0];
    const failureCount =
      builder && builder.first_failure_build_number === 0
        ? undefined
        : builder.latest_failure_build_number -
          builder.first_failure_build_number +
          1;
    const isNewFailure = failureCount === 1;
    if (isNewFailure) {
      categories.newFailures.push(alert);
    } else {
      categories.consistentFailures.push(alert);
    }
  }
  return categories;
};

// filterAlerts returns the alerts that match the given filter string typed by the user.
// alerts can match in step name, builder name, test id, or whatever else is useful to users.
const filterAlerts = (alerts: AlertJson[], filter: string): AlertJson[] => {
  if (filter === '') {
    return alerts;
  }
  const re = new RegExp(filter, 'i');
  return alerts.filter((alert) => {
    if (
      alert.extension.builders.filter(
        (b) => re.test(b.bucket) || re.test(b.builder_group) || re.test(b.name),
      ).length > 0
    ) {
      return true;
    }
    if (
      alert.extension.reason?.tests?.filter(
        (t) => re.test(t.test_id) || re.test(t.test_id),
      ).length > 0
    ) {
      return true;
    }
    return re.test(alert.title) || re.test(alert.extension.reason?.step);
  });
};
