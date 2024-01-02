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

import Box from '@mui/material/Box';
import Link from '@mui/material/Link';

import { LuciBisectionResult } from '@/monitoring/util/server_json';

import { CulpritSection } from './culprit_section';
import { HeuristicResult } from './heuristic_result';
import { NthSectionResult } from './nth_section_result';
import { generateAnalysisUrl } from './util';

interface LuciBisectionResultSectionProps {
  result: LuciBisectionResult | null;
}

export const LuciBisectionResultSection = (
  props: LuciBisectionResultSectionProps,
) => {
  if (props.result == null) {
    return <></>;
  }

  if (!props.result.is_supported) {
    return <>LUCI Bisection does not support the failure in this builder.</>;
  }

  if (!props.result.analysis) {
    return <>LUCI Bisection couldn&apos;t find an analysis for this failure.</>;
  }

  // If there is a culprit, display it
  const culprits = props.result.analysis.culprits ?? [];
  if (culprits.length > 0) {
    return (
      <CulpritSection
        culprits={culprits}
        failed_bbid={props.result.failed_bbid}
      ></CulpritSection>
    );
  }

  return (
    <>
      <Link
        href={generateAnalysisUrl(props.result.failed_bbid)}
        target="_blank"
        rel="noopener"
      >
        LUCI Bisection
      </Link>
      &nbsp; results
      <Box sx={{ margin: '5px' }}>
        <NthSectionResult
          nth_section_result={props.result.analysis.nth_section_result}
        ></NthSectionResult>
      </Box>
      <Box sx={{ margin: '5px' }}>
        <HeuristicResult
          heuristic_result={props.result.analysis.heuristic_result}
        ></HeuristicResult>
      </Box>
    </>
  );
};
