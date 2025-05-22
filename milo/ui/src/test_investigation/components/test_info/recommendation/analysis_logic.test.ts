// src/test_investigation/components/test_info/recommendation/analysis_logic.test.ts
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

import { DateTime } from 'luxon';

import * as commonTimeUtils from '@/common/tools/time_utils';
import {
  Segment,
  Segment_Counts as SegmentCounts,
} from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_variant_branches.pb';
import {
  TestVerdict_Status,
  TestVerdict_StatusOverride,
} from '@/proto/go.chromium.org/luci/analysis/proto/v1/test_verdict.pb';
import { Invocation } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/invocation.pb';
import { TestVariant } from '@/proto/go.chromium.org/luci/resultdb/proto/v1/test_variant.pb';

import {
  AnalysisData,
  explainExonerated,
  explainFlaky,
  findInvocationSegment,
  generateAnalysisPoints,
  invocationNotInSegment,
  isPresubmitRun,
  noSources,
  postsubmitCurrentStatus,
  presubmitBrokenInPostsubmit,
  presubmitFlakyInPostsubmit,
  segmentFailureRatePercent,
} from './analysis_logic';

// Mock dependencies
jest.mock('@/common/tools/time_utils', () => ({
  displayApproxDuartion: jest.fn(),
}));

const NOW = DateTime.fromISO('2024-01-10T12:00:00Z');

// Helper to create mock segments
const createMockSegment = (
  startPos: string,
  endPos: string,
  unexpected: number,
  total: number,
  startHour?: string,
): Segment =>
  Segment.fromPartial({
    startPosition: startPos,
    endPosition: endPos,
    counts: SegmentCounts.fromPartial({
      unexpectedResults: unexpected,
      totalResults: total,
    }),
    startHour: startHour || undefined,
  });

describe('Analysis Logic Helpers', () => {
  describe('isPresubmitRun', () => {
    it('should return false if invocation is null', () => {
      expect(isPresubmitRun(null)).toBe(false);
    });
    it('should return false for invocation with empty changelists', () => {
      const inv = Invocation.fromPartial({
        sourceSpec: { sources: { changelists: [] } },
      });
      expect(isPresubmitRun(inv)).toBe(false);
    });
    it('should return true for invocation with changelists', () => {
      const inv = Invocation.fromPartial({
        sourceSpec: {
          sources: { changelists: [{ host: 'gerrit', change: '123' }] },
        },
      });
      expect(isPresubmitRun(inv)).toBe(true);
    });
  });

  describe('findInvocationSegment', () => {
    const segments = [
      createMockSegment('100', '110', 0, 0), // index 0
      createMockSegment('90', '99', 0, 0), // index 1
    ];
    it('should return -1 if no commit position', () => {
      const inv = Invocation.fromPartial({});
      expect(findInvocationSegment(segments, inv)).toBe(-1);
    });
    it('should return correct index if position is within a segment', () => {
      const inv = Invocation.fromPartial({
        sourceSpec: { sources: { gitilesCommit: { position: '95' } } },
      });
      expect(findInvocationSegment(segments, inv)).toBe(1);
    });
    it('should return -1 for empty segments array', () => {
      const inv = Invocation.fromPartial({
        sourceSpec: { sources: { gitilesCommit: { position: '95' } } },
      });
      expect(findInvocationSegment([], inv)).toBe(-1);
    });
  });

  describe('segmentFailureRatePercent', () => {
    it('should return undefined if segment has no counts', () => {
      const segment = Segment.fromPartial({
        startPosition: '0',
        endPosition: '0',
      });
      expect(segmentFailureRatePercent(segment)).toBeUndefined();
    });
    it('should return undefined if segment has totalResults as 0', () => {
      const segment = createMockSegment('0', '0', 0, 0);
      expect(segmentFailureRatePercent(segment)).toBeUndefined();
    });
    it('should return 50% for half unexpected results', () => {
      const segment = createMockSegment('0', '0', 50, 100);
      expect(segmentFailureRatePercent(segment)).toBe(50);
    });
  });
});

describe('AnalysisPointGenerators', () => {
  let mockData: AnalysisData;

  beforeEach(() => {
    mockData = {
      invocation: Invocation.fromPartial({
        sourceSpec: { sources: { gitilesCommit: { position: '105' } } },
      }),
      testVariant: TestVariant.fromPartial({
        statusV2: TestVerdict_Status.FAILED,
        statusOverride: TestVerdict_StatusOverride.STATUS_OVERRIDE_UNSPECIFIED,
      }),
      segments: [],
      now: NOW,
    };
    (commonTimeUtils.displayApproxDuartion as jest.Mock).mockReturnValue(
      'some time',
    );
  });

  describe('noSources', () => {
    it('should return warning if commit position is missing', () => {
      mockData.invocation = Invocation.fromPartial({
        sourceSpec: { sources: { gitilesCommit: {} } },
      });
      const result = noSources(mockData);
      expect(result).toHaveLength(1);
      expect(result[0].text).toContain('History analysis is unavailable');
      expect(result[0].status).toBe('warning');
    });
    it('should return empty array if commit position exists', () => {
      expect(noSources(mockData)).toEqual([]);
    });
  });

  describe('explainFlaky', () => {
    it('should return success message if test is flaky', () => {
      mockData.testVariant = {
        ...mockData.testVariant,
        statusV2: TestVerdict_Status.FLAKY,
      };
      const result = explainFlaky(mockData);
      expect(result).toHaveLength(1);
      expect(result[0].text).toContain('This test is flaky');
      expect(result[0].status).toBe('success');
    });
  });

  describe('explainExonerated', () => {
    it('should return success message if test is exonerated', () => {
      mockData.testVariant = {
        ...mockData.testVariant,
        statusOverride: TestVerdict_StatusOverride.EXONERATED,
      };
      const result = explainExonerated(mockData);
      expect(result).toHaveLength(1);
      expect(result[0].text).toContain('This test is exonerated');
      expect(result[0].status).toBe('success');
    });
  });

  describe('invocationNotInSegment', () => {
    beforeEach(() => {
      mockData.invocation = Invocation.fromPartial({
        name: 'inv1',
        sourceSpec: {
          sources: {
            changelists: [{ host: 'gerrit', change: '123' }],
            gitilesCommit: { position: '200' }, // Position not in segments
          },
        },
      });
      mockData.testVariant = {
        ...mockData.testVariant,
        statusV2: TestVerdict_Status.FAILED,
      };
      mockData.segments = [createMockSegment('100', '110', 10, 100)];
    });

    it('should return empty if not a presubmit run', () => {
      mockData.invocation = Invocation.fromPartial({
        sourceSpec: { sources: { gitilesCommit: { position: '200' } } },
      });
      expect(invocationNotInSegment(mockData)).toEqual([]);
    });

    it('should return empty if test variant did not fail', () => {
      mockData.testVariant = {
        ...mockData.testVariant,
        statusV2: TestVerdict_Status.PASSED,
      };
      expect(invocationNotInSegment(mockData)).toEqual([]);
    });

    it('should return empty if segments are undefined or empty', () => {
      mockData.segments = undefined;
      expect(invocationNotInSegment(mockData)).toEqual([]);
      mockData.segments = [];
      expect(invocationNotInSegment(mockData)).toEqual([]);
    });

    it('should return warning if invocation not in segment and preconditions met', () => {
      const result = invocationNotInSegment(mockData);
      expect(result).toHaveLength(1);
      expect(result[0].status).toBe('warning');
      expect(result[0].text).toContain(
        'The source postion of this invocation does not belong to any test result segment',
      );
      const expectedJson = JSON.stringify({
        sourceSpec: mockData.invocation.sourceSpec,
        segments: mockData.segments,
      });
      expect(result[0].text).toContain(expectedJson);
    });

    it('should return empty if invocation is found in a segment', () => {
      mockData.invocation = Invocation.fromPartial({
        ...mockData.invocation,
        sourceSpec: {
          ...mockData.invocation.sourceSpec,
          sources: {
            ...mockData.invocation.sourceSpec?.sources,
            gitilesCommit: { position: '105' },
          },
        },
      });
      expect(invocationNotInSegment(mockData)).toEqual([]);
    });
  });

  describe('presubmitBrokenInPostsubmit', () => {
    beforeEach(() => {
      mockData.invocation = Invocation.fromPartial({
        sourceSpec: {
          sources: {
            changelists: [{ host: 'gerrit', change: '123' }],
            gitilesCommit: { position: '105' },
          },
        },
      });
      mockData.testVariant = {
        ...mockData.testVariant,
        statusV2: TestVerdict_Status.FAILED,
      };
    });

    it('should return empty if invocation segment not found', () => {
      mockData.invocation = Invocation.fromPartial({
        ...mockData.invocation,
        sourceSpec: {
          ...mockData.invocation.sourceSpec,
          sources: {
            ...mockData.invocation.sourceSpec?.sources,
            gitilesCommit: { position: '1000' },
          },
        },
      });
      mockData.segments = [createMockSegment('100', '109', 98, 100)];
      expect(presubmitBrokenInPostsubmit(mockData)).toEqual([]);
    });

    it('should return messages if broken and now passing', () => {
      mockData.segments = [
        createMockSegment('110', '120', 0, 100),
        createMockSegment('100', '109', 98, 100),
      ];
      const result = presubmitBrokenInPostsubmit(mockData);
      expect(result).toHaveLength(2);
      expect(result[0].status).toBe('error');
      expect(result[1].status).toBe('success');
    });
  });

  describe('presubmitFlakyInPostsubmit', () => {
    beforeEach(() => {
      mockData.invocation = Invocation.fromPartial({
        sourceSpec: {
          sources: {
            changelists: [{ host: 'gerrit', change: '123' }],
            gitilesCommit: { position: '105' },
          },
        },
      });
    });
    it('should return empty if invocation segment not found', () => {
      mockData.invocation = Invocation.fromPartial({
        ...mockData.invocation,
        sourceSpec: {
          ...mockData.invocation.sourceSpec,
          sources: {
            ...mockData.invocation.sourceSpec?.sources,
            gitilesCommit: { position: '1000' },
          },
        },
      });
      mockData.segments = [createMockSegment('100', '109', 50, 100)];
      expect(presubmitFlakyInPostsubmit(mockData)).toEqual([]);
    });
    it('should return messages if was flaky and now passing', () => {
      mockData.segments = [
        createMockSegment('110', '120', 2, 100),
        createMockSegment('100', '109', 50, 100),
      ];
      const result = presubmitFlakyInPostsubmit(mockData);
      expect(result).toHaveLength(2);
      expect(result[0].status).toBe('warning');
      expect(result[1].status).toBe('success');
    });
  });

  describe('postsubmitCurrentStatus', () => {
    beforeEach(() => {
      mockData.invocation = Invocation.fromPartial({
        sourceSpec: { sources: { gitilesCommit: { position: '105' } } },
      });
    });
    it('should return empty if invocation segment not found', () => {
      mockData.invocation = Invocation.fromPartial({
        ...mockData.invocation,
        sourceSpec: {
          ...mockData.invocation.sourceSpec,
          sources: {
            ...mockData.invocation.sourceSpec?.sources,
            gitilesCommit: { position: '1000' },
          },
        },
      });
      mockData.segments = [createMockSegment('100', '109', 98, 100)];
      expect(postsubmitCurrentStatus(mockData)).toEqual([]);
    });
    it('should report "already fixed" if applicable', () => {
      mockData.segments = [
        createMockSegment(
          '110',
          '120',
          2,
          100,
          NOW.minus({ hours: 1 }).toISO()!,
        ),
        createMockSegment(
          '100',
          '109',
          98,
          100,
          NOW.minus({ hours: 2 }).toISO()!,
        ),
      ];
      (commonTimeUtils.displayApproxDuartion as jest.Mock).mockReturnValueOnce(
        '1 hour',
      );
      const result = postsubmitCurrentStatus(mockData);
      expect(result).toHaveLength(1);
      expect(result[0]).toEqual({
        text: 'This test was already fixed 1 hour ago',
        status: 'success',
      });
    });
  });
});

describe('generateAnalysisPoints', () => {
  let mockInvocation: Invocation;
  let mockTestVariant: TestVariant;
  let mockSegments: Segment[];

  beforeEach(() => {
    mockInvocation = Invocation.fromPartial({
      name: 'invDefault',
      sourceSpec: { sources: { gitilesCommit: { position: '100' } } },
    });
    mockTestVariant = TestVariant.fromPartial({
      statusV2: TestVerdict_Status.FAILED,
    });
    mockSegments = [createMockSegment('90', '110', 10, 100)]; // Invocation at '100' is in this segment
  });

  it('should aggregate results including from invocationNotInSegment if its conditions met', () => {
    // Setup for invocationNotInSegment to trigger
    const presubmitInv = Invocation.fromPartial({
      name: 'invPresubmitNoSegment',
      sourceSpec: {
        sources: {
          changelists: [{ host: 'gerrit', change: '123' }],
          gitilesCommit: { position: '200' }, // Not in mockSegments
        },
      },
    });
    const failedVariant = TestVariant.fromPartial({
      statusV2: TestVerdict_Status.FAILED,
    });

    const result = generateAnalysisPoints(
      NOW,
      mockSegments, // Segments exist
      presubmitInv, // Presubmit, position '200'
      failedVariant, // Failed
    );

    expect(result).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          text: expect.stringContaining(
            'The source postion of this invocation does not belong to any test result segment',
          ),
          status: 'warning',
        }),
      ]),
    );
    // Other generators like explainFlaky or explainExonerated might also trigger if conditions are met
    // For this specific case, presubmitBroken/Flaky/postsubmitStatus should return [] because findInvocationSegment is -1 for them.
    // noSources should return [] because position '200' exists.
  });

  it('should aggregate results from other generators if invocationNotInSegment does not trigger', () => {
    // Setup for explainFlaky to trigger, and invocationNotInSegment NOT to trigger
    const postsubmitInv = Invocation.fromPartial({
      // Not presubmit
      name: 'invPostsubmitInSegment',
      sourceSpec: { sources: { gitilesCommit: { position: '100' } } }, // In segment
    });
    const flakyVariant = TestVariant.fromPartial({
      statusV2: TestVerdict_Status.FLAKY,
    });

    const result = generateAnalysisPoints(
      NOW,
      mockSegments,
      postsubmitInv,
      flakyVariant,
    );

    expect(result).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          text: 'This test is flaky (contained both pass and fail results).  It is counted as a pass.',
          status: 'success',
        }),
      ]),
    );
    // Ensure invocationNotInSegment message is NOT present
    expect(result).not.toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          text: expect.stringContaining(
            'The source postion of this invocation does not belong',
          ),
        }),
      ]),
    );
  });

  it('should pass undefined segments if rawSegments is undefined, and generators handle it', () => {
    const resultWithUndefinedSegments = generateAnalysisPoints(
      NOW,
      undefined, // rawSegments is undefined
      mockInvocation,
      mockTestVariant,
    );
    // Most generators return [] if segments are undefined.
    // noSources might still trigger if invocation has no position.
    // explainFlaky/Exonerated are independent of segments.
    // For default mockInvocation (has position) & mockTestVariant (not flaky/exonerated), expect empty.
    expect(resultWithUndefinedSegments).toEqual([]);
  });
});
