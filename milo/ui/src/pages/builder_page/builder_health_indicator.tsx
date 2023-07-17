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

import { useAuthState } from '@/common/components/auth_state_provider';
import { HealthStatus, DomainScopedLinks } from '@/common/services/buildbucket';

interface BuilderHealthIndicatorProps {
  healthStatus: HealthStatus;
}

export function BuilderHealthIndicator({
  healthStatus,
}: BuilderHealthIndicatorProps) {
  const authState = useAuthState();

  return (
    <>
      {healthStatus && (
        <div
          css={{
            display: 'flex',
            flex: '0 auto',
            position: 'relative', // Machine Pool has padding that obscures the bottom half of the link without this
          }}
        >
          <div id="health-indicator">
            <span css={{ color: 'var(--light-text-color)' }}>Health </span>
            <a href={linkUrl(healthStatus.dataLinks, authState.email)}>
              <span
                id="health-text"
                style={buttonStyle(healthStatus.healthScore)}
              >
                {buttonText(healthStatus.healthScore)}
              </span>
            </a>
          </div>
        </div>
      )}
    </>
  );
}

function buttonStyle(healthScore?: string) {
  switch (healthScore) {
    case undefined:
      return {
        color: 'gray',
      };
    case '1':
      return {
        color: 'red',
      };
    case '10':
      return {
        color: 'green',
      };
    default:
      console.error(`Unknown health: ${healthScore}`);
      return {};
  }
}

function buttonText(healthScore?: string) {
  switch (healthScore) {
    case undefined:
      return 'Not set';
    case '1':
      return 'Unhealthy';
    case '10':
      return 'Healthy';
    default:
      console.error(`Unknown health: ${healthScore}`);
      return '';
  }
}

function linkUrl(dataLinks?: DomainScopedLinks, authEmail?: string) {
  const userDomain = authEmail?.split('@')[-1] || '';
  let link = '';
  for (const [linkDomain, linkUrl] of Object.entries(dataLinks || {})) {
    if (linkDomain == userDomain) {
      link = linkUrl;
    }
  }

  return link;
}
