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

import { ClusterMetrics } from '@/services/cluster';
import { Metric } from '@/services/metrics';
import { PriorityThreshold } from '@/services/project';
import { getMockMetricsList } from '@/testing_tools/mocks/metrics_mock';

import { createPriorityRecommendation } from './priority_recommendation';

describe('Test createPriorityRecommendation', () => {
  const metricValues: ClusterMetrics = {
    'human-cls-failed-presubmit': {
      oneDay: { nominal: '98' },
      threeDay: { nominal: '158' },
      sevenDay: { nominal: '167' },
    },
    'critical-failures-exonerated': {
      oneDay: { nominal: '0' },
      threeDay: { nominal: '0' },
      sevenDay: { nominal: '0' },
    },
    'failures': {
      oneDay: { nominal: '7625' },
      threeDay: { nominal: '16052' },
      sevenDay: { nominal: '15800' },
    },
  };
  const metrics: Metric[] = getMockMetricsList();
  const priorities: PriorityThreshold[] = [
    {
      priority: '0',
      threshold: {
        metricThresholds: {
          'human-cls-failed-presubmit': {
            oneDay: '20',
          },
        },
      },
    },
    {
      priority: '1',
      threshold: {
        metricThresholds: {
          'human-cls-failed-presubmit': {
            oneDay: '10',
          },
        },
      },
    },
    {
      priority: '2',
      threshold: {
        metricThresholds: {
          'human-cls-failed-presubmit': {
            sevenDay: '1',
          },
          'critical-failures-exonerated': {
            sevenDay: '1',
          },
        },
      },
    },
  ]

  it('handles empty metric values', () => {
    const r = createPriorityRecommendation({}, metrics, priorities);
    expect(r.recommendation).toBe(undefined);
    expect(r.justification).toEqual([
      {
        priority: '0',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '1d',
            thresholdValue: '20',
            actualValue: '0',
            satisfied: false,
          },
        ],
      },
      {
        priority: '1',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '1d',
            thresholdValue: '10',
            actualValue: '0',
            satisfied: false,
          },
        ],
      },
      {
        priority: '2',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '7d',
            thresholdValue: '1',
            actualValue: '0',
            satisfied: false,
          },
          {
            metricName: 'Presubmit-blocking Failures Exonerated',
            durationKey: '7d',
            thresholdValue: '1',
            actualValue: '0',
            satisfied: false,
          },
        ],
      },
    ]);
  });

  it('handles empty metric definitions', () => {
    const r = createPriorityRecommendation(metricValues, [], priorities);
    expect(r.recommendation).toBe(undefined);
    expect(r.justification).toHaveLength(priorities.length);
  });

  it('handles empty priority config', () => {
    const r = createPriorityRecommendation(metricValues, metrics, []);
    expect(r.recommendation).toBe(undefined);
    expect(r.justification).toHaveLength(0);
  });

  it('recommends the highest satisfied priority', () => {
    const r = createPriorityRecommendation(metricValues, metrics, priorities);
    expect(r).toEqual({
      recommendation: {
        priority: '0',
        satisfied: true,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '1d',
            thresholdValue: '20',
            actualValue: '98',
            satisfied: true,
          },
        ],
      },
      justification: [
        {
          priority: '0',
          satisfied: true,
          criteria: [
            {
              metricName: 'User Cls Failed Presubmit',
              durationKey: '1d',
              thresholdValue: '20',
              actualValue: '98',
              satisfied: true,
            },
          ],
        },
        {
          priority: '1',
          satisfied: true,
          criteria: [
            {
              metricName: 'User Cls Failed Presubmit',
              durationKey: '1d',
              thresholdValue: '10',
              actualValue: '98',
              satisfied: true,
            },
          ],
        },
        {
          priority: '2',
          satisfied: true,
          criteria: [
            {
              metricName: 'User Cls Failed Presubmit',
              durationKey: '7d',
              thresholdValue: '1',
              actualValue: '167',
              satisfied: true,
            },
            {
              metricName: 'Presubmit-blocking Failures Exonerated',
              durationKey: '7d',
              thresholdValue: '1',
              actualValue: '0',
              satisfied: false,
            },
          ],
        },
      ],
    });
  });

  it('does not recommend a priority if the criteria has not been met', () => {
    const lowMetricValues: ClusterMetrics = {
      'human-cls-failed-presubmit': {
        oneDay: { nominal: '0' },
        threeDay: { nominal: '0' },
        sevenDay: { nominal: '0' },
      },
      'critical-failures-exonerated': {
        oneDay: { nominal: '0' },
        threeDay: { nominal: '0' },
        sevenDay: { nominal: '0' },
      },
      'failures': {
        oneDay: { nominal: '7625' },
        threeDay: { nominal: '16052' },
        sevenDay: { nominal: '15800' },
      },
    };
    const r = createPriorityRecommendation(lowMetricValues, metrics, priorities);
    expect(r.recommendation).toBe(undefined);
    expect(r.justification).toEqual([
      {
        priority: '0',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '1d',
            thresholdValue: '20',
            actualValue: '0',
            satisfied: false,
          },
        ],
      },
      {
        priority: '1',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '1d',
            thresholdValue: '10',
            actualValue: '0',
            satisfied: false,
          },
        ],
      },
      {
        priority: '2',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '7d',
            thresholdValue: '1',
            actualValue: '0',
            satisfied: false,
          },
          {
            metricName: 'Presubmit-blocking Failures Exonerated',
            durationKey: '7d',
            thresholdValue: '1',
            actualValue: '0',
            satisfied: false,
          },
        ],
      },
    ]);
  });


  it('does not recommend a priority if the criteria for lower priorities has not been met', () => {
    // The below metrics do not conceptually make sense, but are based on
    // specifically satisfying some priority criteria but not others.
    const trickMetricValues: ClusterMetrics = {
      'human-cls-failed-presubmit': {
        oneDay: { nominal: '27' },
        threeDay: { nominal: '0' },
        sevenDay: { nominal: '0' },
      },
      'critical-failures-exonerated': {
        oneDay: { nominal: '0' },
        threeDay: { nominal: '0' },
        sevenDay: { nominal: '0' },
      },
      'failures': {
        oneDay: { nominal: '7625' },
        threeDay: { nominal: '16052' },
        sevenDay: { nominal: '15800' },
      },
    };
    const r = createPriorityRecommendation(trickMetricValues, metrics, priorities);
    expect(r.recommendation).toBe(undefined);
    expect(r.justification).toEqual([
      {
        priority: '0',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '1d',
            thresholdValue: '20',
            actualValue: '27',
            satisfied: true,
          },
        ],
      },
      {
        priority: '1',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '1d',
            thresholdValue: '10',
            actualValue: '27',
            satisfied: true,
          },
        ],
      },
      {
        priority: '2',
        satisfied: false,
        criteria: [
          {
            metricName: 'User Cls Failed Presubmit',
            durationKey: '7d',
            thresholdValue: '1',
            actualValue: '0',
            satisfied: false,
          },
          {
            metricName: 'Presubmit-blocking Failures Exonerated',
            durationKey: '7d',
            thresholdValue: '1',
            actualValue: '0',
            satisfied: false,
          },
        ],
      },
    ]);
  });
});