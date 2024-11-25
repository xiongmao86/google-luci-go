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

import { createContext, useContext, useEffect, useMemo } from 'react';
import { useLocalStorage } from 'react-use';

import { useAuthState } from '@/common/components/auth_state_provider';

import { hashStringToNum } from '../tools/string_utils';

export interface FeatureFlagConfig {
  key: string;
  name: string;
  percentage: number;
  description: string;
  trackingBug: string;
}

export interface FeatureFlagStatus {
  config: FeatureFlagConfig;
  activeStatus: boolean;
}

interface FeatureFlagsContext {
  availableFlags: Map<string, FeatureFlagStatus>;
  addFlagToAvailableFlags: (flagStatus: FeatureFlagStatus) => void;
  removeFlagFromAvailableFlags: (config: FeatureFlagConfig) => void;
}

export const FlagsCtx = createContext<FeatureFlagsContext | null>(null);

export function useAvailableFlags() {
  const ctx = useContext(FlagsCtx);
  if (!ctx) {
    throw new Error(
      'useAvailableFlags can only be used in a FeatureFlagsProvider',
    );
  }
  return ctx.availableFlags;
}

export function useAddFlagToAvailableFlags() {
  const ctx = useContext(FlagsCtx);
  if (!ctx) {
    throw new Error(
      'useAddFlagToAvailableFlags can only be used in a FeatureFlagsProvider',
    );
  }
  return ctx.addFlagToAvailableFlags;
}

export function useRemoveFlagFromAvailableFlags() {
  const ctx = useContext(FlagsCtx);
  if (!ctx) {
    throw new Error(
      'useRemoveFlagFromAvailableFlags can only be used in a FeatureFlagsProvider',
    );
  }
  return ctx.removeFlagFromAvailableFlags;
}

/**
 * Accepts a feature flag config and returns a boolean of whether the flag is on or off.
 */
export function useFeatureFlag(featureFlagConfig: FeatureFlagConfig): boolean {
  const { email } = useAuthState();
  const addFlagToAvailableFlags = useAddFlagToAvailableFlags();
  const removeFlagFromAvailableFlags = useRemoveFlagFromAvailableFlags();
  const stableFeatureFlagsConfig: FeatureFlagConfig = useMemo(() => {
    return {
      key: featureFlagConfig.key,
      name: featureFlagConfig.name,
      description: featureFlagConfig.description,
      percentage: featureFlagConfig.percentage,
      trackingBug: featureFlagConfig.trackingBug,
    };
  }, [
    featureFlagConfig.description,
    featureFlagConfig.key,
    featureFlagConfig.name,
    featureFlagConfig.percentage,
    featureFlagConfig.trackingBug,
  ]);

  // Check the local storage to see if the user has overriden the feature flag value.
  const [overrideValue] = useLocalStorage(
    `featureFlag:${stableFeatureFlagsConfig.key}:${stableFeatureFlagsConfig.name}`,
  );
  const flagStatus = useMemo(() => {
    if (overrideValue) {
      // Values other than on or off are ignored.
      if (overrideValue === 'on') {
        return true;
      } else if (overrideValue === 'off') {
        return false;
      }
    } else {
      const flagHash = hashStringToNum(
        `${stableFeatureFlagsConfig.key}:${stableFeatureFlagsConfig.name}:${email}`,
      );
      // We are using Math.abs as the values returned by hashStringToNum can be negative.
      const userActivationThreshold = Math.abs(flagHash % 80) + 1;
      return userActivationThreshold <= stableFeatureFlagsConfig.percentage;
    }
    return false;
  }, [
    email,
    stableFeatureFlagsConfig.key,
    stableFeatureFlagsConfig.name,
    stableFeatureFlagsConfig.percentage,
    overrideValue,
  ]);

  useEffect(() => {
    addFlagToAvailableFlags({
      config: stableFeatureFlagsConfig,
      activeStatus: flagStatus,
    });
    return () => removeFlagFromAvailableFlags(stableFeatureFlagsConfig);
  }, [
    addFlagToAvailableFlags,
    stableFeatureFlagsConfig,
    flagStatus,
    removeFlagFromAvailableFlags,
  ]);

  // we always return false if the user is not logged in.
  if (!email) {
    return false;
  }
  return flagStatus;
}
