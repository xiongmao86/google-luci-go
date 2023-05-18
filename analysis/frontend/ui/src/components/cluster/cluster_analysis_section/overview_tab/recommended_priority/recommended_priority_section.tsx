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

import CloseIcon from '@mui/icons-material/Close';
import Button from '@mui/material/Button';
import CircularProgress from '@mui/material/CircularProgress';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import Grid from '@mui/material/Grid';
import IconButton from '@mui/material/IconButton';
import Stack from '@mui/material/Stack';
import Typography from '@mui/material/Typography';

import PanelHeading from '@/components/headings/panel_heading/panel_heading';
import HelpTooltip from '@/components/help_tooltip/help_tooltip';
import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import useFetchClusterAndMetrics from '@/hooks/use_fetch_cluster_and_metrics';
import { useFetchProjectConfig } from '@/hooks/use_fetch_project_config';
import { ClusterMetrics } from '@/services/cluster';
import { Metric } from '@/services/metrics';
import {
  PriorityThreshold,
  ProjectConfig,
} from '@/services/project';

import { ClusterContext } from '../../../cluster_context';
import {
  constructCriteriumLabel,
  PriorityExplanationSection,
} from './priority_explanation_section';
import { createPriorityRecommendation } from './priority_recommendation';

const bugPriorityTooltipText = 'The priority that LUCI Analysis recommends for the bug associated with this cluster.'

export const RecommendedPrioritySection = () => {
  const clusterId = useContext(ClusterContext);

  const {
    isLoading: isConfigLoading,
    data: projectConfig,
    error: configError,
  } = useFetchProjectConfig(clusterId.project);

  const {
    isLoading: isClusterOrMetricsLoading,
    clusterError,
    metricsError,
    cluster,
    metrics
  } = useFetchClusterAndMetrics(clusterId.project, clusterId.algorithm, clusterId.id);

  return (
    <Grid container columns={24} alignItems="center">
      <Grid item xs="auto">
        <PanelHeading>
          Recommended Bug Priority<HelpTooltip text={bugPriorityTooltipText} />
        </PanelHeading>
      </Grid>
      <Grid item xs={1} />
      <Grid item xs>
        {configError && (
          <LoadErrorAlert entityName="project config" error={configError} />
        )}
        {!configError && clusterError && (
          <LoadErrorAlert entityName="cluster" error={clusterError} />
        )}
        {!configError && !clusterError && metricsError && (
          <LoadErrorAlert entityName="metrics" error={metricsError} />
        )}
        {!(configError || clusterError || metricsError) &&
          (isConfigLoading || isClusterOrMetricsLoading) && (
            <CircularProgress />
          )}
        {projectConfig && cluster && metrics && (
          <PriorityLabel
            metricValues={cluster?.metrics || {}}
            metrics={metrics}
            projectConfig={projectConfig} ></PriorityLabel>
        )}
      </Grid>
    </Grid>
  );
};

interface Props {
  metricValues: ClusterMetrics;
  metrics: Metric[];
  projectConfig: ProjectConfig;
}

const PriorityLabel = ({ metricValues, metrics, projectConfig }: Props) => {
  const [open, setOpen] = useState(false);

  // Handlers for opening/closing the bug priority recommendation dialog.
  const handleClickOpen = () => {
    setOpen(true);
  };
  const handleClose = () => {
    setOpen(false);
  };

  // Initialize the priorities by preferencing Buganizer configs over Monorail.
  let priorities: PriorityThreshold[] = projectConfig.buganizer?.priorities || projectConfig.monorail?.priorities || [];

  // Only overwrite the priorities if the bug system has been specified in the
  // project config, and the bug system's config is also available.
  if (projectConfig.bugSystem === "BUGANIZER") {
    if (projectConfig.buganizer && projectConfig.buganizer.priorities) {
      priorities = projectConfig.buganizer.priorities;
    }
  } else if (projectConfig.bugSystem === "MONORAIL") {
    if (projectConfig.monorail && projectConfig.monorail.priorities) {
      priorities = projectConfig.monorail.priorities;
    }
  }

  const recommendation = createPriorityRecommendation(
    metricValues,
    metrics,
    priorities,
  );

  const recommendedPriority = recommendation.recommendation;
  const priorityLabel = recommendedPriority?.priority || "N/A";
  const satisfiedCriteria = recommendedPriority?.criteria.filter(c => c.satisfied) || [];
  const criteriaColor = recommendedPriority ? "warning" : "info";

  return (
    <div data-testid="priority-label">
      <Typography component="span">
        {priorityLabel}{satisfiedCriteria.length > 0 && " due to"}
      </Typography>
      <Button
        variant="outlined"
        color={criteriaColor}
        onClick={handleClickOpen}
        sx={{ textTransform: "none", marginLeft: "0.5rem" }} >
        {satisfiedCriteria.length > 0 ?
          <Stack direction="column" alignItems="start">
            {satisfiedCriteria.map((criteria) =>
              <div key={criteria.metricName}>
                {constructCriteriumLabel(criteria)}
              </div>
            )}
          </Stack> :
          <div>Why?</div>
        }
      </Button>
      <Dialog open={open} onClose={handleClose} maxWidth="lg" fullWidth>
        <DialogTitle>
          Why is the recommended bug priority {priorityLabel}?
          <IconButton
            aria-label="close"
            onClick={handleClose}
            sx={{
              position: "absolute",
              right: 8,
              top: 8,
              color: (theme) => theme.palette.grey[500],
            }}>
            <CloseIcon />
          </IconButton>
        </DialogTitle>
        <DialogContent>
          <PriorityExplanationSection
            recommendation={recommendation} />
        </DialogContent>
        <DialogActions>
          <Button
            data-testid="priority-explanation-dialog-close"
            onClick={handleClose}>
            Close
          </Button>
        </DialogActions>
      </Dialog>
    </div>
  );
}
