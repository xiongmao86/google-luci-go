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

import { useContext } from 'react';
import dayjs from 'dayjs';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';
import { SanitizedHtml } from '@/components/sanitized_html/sanitized_html';
import HelpTooltip from '@/components/help_tooltip/help_tooltip';
import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import CentralizedProgress from '@/components/centralized_progress/centralized_progress';
import { ClusterContext } from '@/components/cluster/cluster_context';
import useFetchCluster from '@/hooks/use_fetch_cluster';
import { BugManagementPolicy } from '@/services/project';
import { StatusChip } from '../status_chip/status_chip';

import { PriorityChip } from '../priority_chip/priority_chip';
import { OverviewTabContextData } from '../../overview_tab_context';
import {
  Problem,
} from '../problems';
import { criteriaForPolicy, Criterium } from './criteria';

const problemDescriptionTooltipText = 'Information about the problem and why it should be fixed. Supplied by the policy owner.';
const actionDescriptionTooltipText = 'Information about the problem and why its resolution matters. Supplied by the policy owner.';
const reactivationCriteriaTooltipText = 'The condition that, if met, that will cause LUCI Analysis to re-open this problem. This is configured by the policy owner.';
const resolutionCriteriaTooltipText = 'The condition that must be met for this problem to be considered resolved. This is configured by the policy owner. Once all problems are resolved, LUCI Analysis will automatically close the associated bug (if the Update Bug option is enabled on the rule).';
const policyOwnersTooltipText = 'The contacts from your project which own the policy which identified this problem.';
const activeSinceTooltipText = 'When this problem started (when the policy activation criteria was met).';
const resolvedSinceTooltipText = 'When this problem stopped (when the policy resolution criteria was met).';

const criteriumLabel = (criterium: Criterium) => {
  return (
    <>
      <Tooltip arrow title={criterium.metricDescription}>
        <Typography component='span' sx={{
          textDecoration: 'underline',
          textDecorationStyle: 'dotted',
          textUnderlinePosition: 'under',
          fontSize: 'inherit',
        }}>
          {criterium.metricName}
        </Typography>
      </Tooltip>
      &nbsp;({criterium.durationKey}) (value: {criterium.currentValue}) {criterium.greaterThanOrEqual ? '\u2265' : '<'} {criterium.thresholdValue}
    </>
  );
};

interface CriteriaSectionProps {
  policy: BugManagementPolicy;
  showActivationCriteria: boolean; // whether we are to show the activation or deactivation criteria.
}

const CriteriaSection = ({ policy, showActivationCriteria }: CriteriaSectionProps) => {
  const { metrics } = useContext(OverviewTabContextData);
  const clusterId = useContext(ClusterContext);
  const {
    isLoading: isLoading,
    error: error,
    data: cluster,
  } = useFetchCluster(clusterId.project, clusterId.algorithm, clusterId.id);

  const criteria = criteriaForPolicy(policy, metrics, cluster?.metrics, showActivationCriteria);

  return (
    <>
      {error && (
        <LoadErrorAlert entityName="cluster" error={error} />
      )}
      {!error && isLoading && (
        <CentralizedProgress />
      )}
      {
        cluster && (
          criteria.map((criterium, i) => {
            return <Box
              key={`${criterium.metricId}:${criterium.durationKey}`} sx={{ paddingBottom: '8px' }}>
              <Chip
                variant="outlined"
                color={criterium.satisfied ? 'success' : 'default'}
                label={criteriumLabel(criterium)} />
              {(i < criteria.length - 1) &&
                // A policy activates if ANY of the possible metric thresholds is met (i.e. OR of criteria),
                // whereas deactivation only occurs if ALL possible metric thresholds are no longer met
                // (i.e. an AND of criteria).
                <Typography
                  component="span"
                  sx={{ paddingLeft: '0.5rem' }} >
                  { showActivationCriteria ? 'OR' : 'AND' }
                </Typography>
              }
            </Box>;
          })
        )
      }
    </>
  );
};

export interface Props {
  problem: Problem
}

export const ProblemExplanationSection = ({ problem }: Props) => {
  return <>
    <Typography component="div" gutterBottom>
      <StatusChip isActive={problem.state.isActive} />
      {
        problem.state.isActive &&
            <>
              &nbsp;
              <PriorityChip priority={problem.policy.priority} />
            </>
      }
    </Typography>
    <Typography component="h6" paddingTop='0.5rem' sx={{ fontWeight: 'bold' }}>
      Problem description<HelpTooltip text={problemDescriptionTooltipText} />
    </Typography>
    <Typography component="div" gutterBottom>
      <SanitizedHtml html={problem.policy.explanation.problemHtml} />
    </Typography>
    <Typography component="h6" paddingTop='0.5rem' sx={{ fontWeight: 'bold' }}>
      How to resolve<HelpTooltip text={actionDescriptionTooltipText} />
    </Typography>
    <Typography component="div" gutterBottom>
      <SanitizedHtml html={problem.policy.explanation.actionHtml} />
    </Typography>
    {
      problem.state.isActive &&
          <>
            <Typography component="h6" paddingTop='0.5rem' sx={{ fontWeight: 'bold' }}>
              Resolution Criteria<HelpTooltip text={resolutionCriteriaTooltipText} />
            </Typography>
            <Typography component="div" gutterBottom>
              <CriteriaSection policy={problem.policy} showActivationCriteria={false}/>
            </Typography>
            <Typography component="h6" paddingTop='0.5rem' sx={{ fontWeight: 'bold' }}>
              Active since<HelpTooltip text={activeSinceTooltipText} />
            </Typography>
            <Typography gutterBottom>
              {dayjs.utc(problem.state.lastActivationTime).local().fromNow()}
            </Typography>
          </>
    }
    {
      !problem.state.isActive &&
          <>
            <Typography component="h6" paddingTop='0.5rem' sx={{ fontWeight: 'bold' }}>
              Re-activation Criteria<HelpTooltip text={reactivationCriteriaTooltipText} />
            </Typography>
            <Typography component="div" gutterBottom>
              <CriteriaSection policy={problem.policy} showActivationCriteria={true}/>
            </Typography>
            <Typography component="h6" paddingTop='0.5rem' sx={{ fontWeight: 'bold' }}>
              Resolved since<HelpTooltip text={resolvedSinceTooltipText} />
            </Typography>
            <Typography gutterBottom>
              {dayjs.utc(problem.state.lastDeactivationTime).local().fromNow()}
            </Typography>
          </>
    }
    <Typography component="h6" paddingTop='0.5rem' sx={{ fontWeight: 'bold' }}>
          Policy owner(s)<HelpTooltip text={policyOwnersTooltipText} />
    </Typography>
    <Typography>
      {problem.policy.owners.join(', ')}
    </Typography>
  </>;
};
