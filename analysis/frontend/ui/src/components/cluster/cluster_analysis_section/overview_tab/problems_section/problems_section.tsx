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

import {
  useContext,
  useState,
} from 'react';

import Box from '@mui/material/Box';
import Chip from '@mui/material/Chip';
import Typography from '@mui/material/Typography';
import Link from '@mui/material/Link';
import Table from '@mui/material/Table';
import TableHead from '@mui/material/TableHead';
import TableRow from '@mui/material/TableRow';
import TableBody from '@mui/material/TableBody';
import TableCell from '@mui/material/TableCell';
import dayjs from 'dayjs';
import CloseIcon from '@mui/icons-material/Close';
import Dialog from '@mui/material/Dialog';
import DialogTitle from '@mui/material/DialogTitle';
import IconButton from '@mui/material/IconButton';
import DialogContent from '@mui/material/DialogContent';
import DialogActions from '@mui/material/DialogActions';
import Button from '@mui/material/Button';
import CentralizedProgress from '@/components/centralized_progress/centralized_progress';
import { ClusterContext } from '@/components/cluster/cluster_context';
import PanelHeading from '@/components/headings/panel_heading/panel_heading';
import HelpTooltip from '@/components/help_tooltip/help_tooltip';
import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import { useFetchProjectConfig } from '@/hooks/use_fetch_project_config';
import { BugManagement } from '@/services/project';
import useFetchRule from '@/hooks/use_fetch_rule';
import { BugManagementState } from '@/services/rules';
import { Problem, problemsByDescendingActiveAndPriority } from './problems';
import { PriorityChip } from './priority_chip/priority_chip';
import { StatusChip } from './status_chip/status_chip';
import { ProblemExplanationSection } from './problems_explanation_section/problems_explanation_section';

const problemsTooltipText = 'The problems this cluster has been identified as causing, based on policies configured by your project. Resolve all active problems to close this bug.';

export const ProblemsSection = () => {
  const clusterId = useContext(ClusterContext);
  if (clusterId.algorithm != 'rules') {
    throw new Error('problems section should only be shown on rules');
  }

  const {
    isLoading: isConfigLoading,
    data: projectConfig,
    error: configError,
  } = useFetchProjectConfig(clusterId.project);

  const {
    isLoading: isRuleLoading,
    data: rule,
    error: ruleError,
  } = useFetchRule(clusterId.id, clusterId.project);

  return (
    <Box>
      <PanelHeading>
        Problems<HelpTooltip text={problemsTooltipText} />
      </PanelHeading>
      {configError && (
        <LoadErrorAlert entityName="project config" error={configError} />
      )}
      {!configError && ruleError && (
        <LoadErrorAlert entityName="rule" error={ruleError} />
      )}
      {!(configError || ruleError) &&
        (isConfigLoading || isRuleLoading) && (
        <CentralizedProgress />
      )
      }
      {projectConfig && rule && (
        <ProblemsSummary
          bugManagementState={rule.bugManagementState}
          config={projectConfig.bugManagement}></ProblemsSummary>
      )}
    </Box>
  );
};

interface Props {
  bugManagementState: BugManagementState;
  config: BugManagement | undefined;
}

const ProblemsSummary = ({ bugManagementState, config }: Props) => {
  const [openProblem, setOpenProblem] = useState<Problem | undefined>(undefined);

  // Handler for closing the problem explanation dialog.
  const handleClose = () => {
    setOpenProblem(undefined);
  };

  const problems = problemsByDescendingActiveAndPriority(config, bugManagementState);

  return (
    <Box data-testid="problem-summary">
      <ProblemExplanationDialog openProblem={openProblem} handleClose={handleClose} />
      {
        problems.length > 0 && (
          <Table size="small" sx={{ width: 'initial' }}>
            <TableHead>
              <TableRow>
                <TableCell sx={{ fontSize: '1rem', paddingLeft: '0px' }}>Name</TableCell>
                <TableCell sx={{ fontSize: '1rem' }}>Status</TableCell>
                <TableCell sx={{ fontSize: '1rem' }}>Priority</TableCell>
                <TableCell sx={{ fontSize: '1rem' }}>Active since</TableCell>
                <TableCell></TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {
                problems.map((p) => {
                  const handleOpenClicked = () => {
                    setOpenProblem(p);
                  };
                  return <TableRow key={p.policy.id} data-testid={'policy-row-' + p.policy.id}>
                    <TableCell sx={{ fontSize: '1rem', paddingLeft: '0px', textDecoration: p.state.isActive ? 'none' : 'line-through' }}>{p.policy.humanReadableName}</TableCell>
                    <TableCell sx={{ fontSize: '1rem' }}><StatusChip isActive={p.state.isActive} /></TableCell>
                    <TableCell sx={{ fontSize: '1rem' }}>{ p.state.isActive ? <PriorityChip priority={p.policy.priority} /> : '-' }</TableCell>
                    <TableCell sx={{ fontSize: '1rem' }}>{ p.state.isActive ? dayjs.utc(p.state.lastActivationTime).local().fromNow() : '-' }</TableCell>
                    <TableCell>
                      <Chip
                        aria-label="View details of problems"
                        variant="outlined"
                        color="default"
                        onClick={handleOpenClicked}
                        label={
                          <Typography variant="button">more info</Typography>
                        }
                        sx={{ borderRadius: 1 }} />
                    </TableCell>
                  </TableRow>;
                })
              }
            </TableBody>
          </Table>
        )
      }
      {
        (config && config.policies && config.policies.length > 0) && (
          <>
            {problems.length == 0 &&
              <Typography>No problems have been identified.</Typography>}
            <Typography sx={{ marginTop: '1rem' }} color="GrayText">
              Problems are identified by <Link
                href="http://goto.google.com/luci-analysis-setup#project-configuration"
                target="_blank"
                rel="noreferrer"
                underline="always">
                policies configured by your project</Link>.
            </Typography>
          </>
        )
      }
      {
        !(config && config.policies && config.policies.length > 0) &&
          <Typography><Link
            href="http://goto.google.com/luci-analysis-setup#project-configuration"
            target="_blank"
            rel="noreferrer"
            underline="always">Configure bug management policies</Link> to surface problems here.</Typography>
      }
    </Box>
  );
};

interface DialogProps {
  openProblem?: Problem;
  handleClose: () => void;
}

export const ProblemExplanationDialog = ({ openProblem, handleClose }: DialogProps) => {
  return (
    <Dialog open={openProblem != undefined} onClose={handleClose} maxWidth="lg" fullWidth>
      <DialogTitle>
        {
          openProblem && (
            <>
              Problem: {openProblem.policy.humanReadableName}
            </>
          )
        }
        <IconButton
          aria-label="Close details of problems"
          onClick={handleClose}
          sx={{
            position: 'absolute',
            right: 8,
            top: 8,
            color: (theme) => theme.palette.grey[500],
          }}>
          <CloseIcon />
        </IconButton>
      </DialogTitle>
      <DialogContent>
        {
          openProblem &&
            <ProblemExplanationSection problem={openProblem} />
        }
      </DialogContent>
      <DialogActions>
        <Button
          data-testid="problem-explanation-dialog-close"
          onClick={handleClose}>
          Close
        </Button>
      </DialogActions>
    </Dialog>
  );
};
