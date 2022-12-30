// Copyright 2022 The LUCI Authors.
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

import CircularProgress from '@mui/material/CircularProgress';
import Grid from '@mui/material/Grid';
import TabPanel from '@mui/lab/TabPanel';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import Typography from '@mui/material/Typography';
import PanelHeading from '@/components/headings/panel_heading/panel_heading';

import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import { ClusterContext } from '../../cluster_context';
import useFetchTransitions from '@/hooks/use_fetch_transitions';
import { TransitionPoint, TransitionPointCommit } from '@/services/cluster';
import Accordion from '@mui/material/Accordion';
import AccordionSummary from '@mui/material/AccordionSummary';
import AccordionDetails from '@mui/material/AccordionDetails';
import Tooltip from '@mui/material/Tooltip';

interface Props {
    // The name of the tab.
    value: string;
}

const TransitionsTab = ({
    value,
}: Props) => {
    const clusterId = useContext(ClusterContext);

    const {
        isLoading,
        isSuccess,
        data: transitions,
        error,
    } = useFetchTransitions(clusterId.project, clusterId.algorithm, clusterId.id);
    return (
        <TabPanel value={value}>
            <PanelHeading>Transitions</PanelHeading>
            {
                isLoading && (
                    <Grid container item alignItems="center" justifyContent="center">
                        <CircularProgress />
                    </Grid>
                )
            }
            {
                error && (
                    <LoadErrorAlert
                        entityName="cluster impact"
                        error={error}
                    />
                )
            }
            {
                isSuccess && transitions && (
                    <TransitionsSection transitions={transitions} />
                )
            }
        </TabPanel>
    );
};

interface TransitionsSectionProps {
    transitions: TransitionPoint[];
}

const TransitionsSection = (props: TransitionsSectionProps) => {
    const ranges = overlappingRanges(props.transitions);
    // const variantIndices = assignVariantIndices(props.transitions);
    // const commits = groupByCommit(props.transitions, variantIndices);
    return <>
        {ranges.map(range => <RangeDisplay range={range} />)}
    </>
}

interface RangeProps {
    range: Range;
}

const RangeDisplay = (props: RangeProps) => {
    const { range } = props;
    return <Accordion>
        <AccordionSummary
            expandIcon={<ExpandMoreIcon />}
            aria-controls="panel1a-content"
            id="panel1a-header"
        >
            <Typography>
                {/* {range.bestPosition} */}
                <span style={{ opacity: 1 }}>{range.minStartPosition}..{range.maxEndPosition}</span>
                <Tooltip title="Confidence (1 - P value)">
                    <span style={{ opacity: 0.75, fontSize: '80%', display: 'inline-block', padding: '0 50px' }}>{((1 - range.transitions?.[0]?.pValue) * 100).toFixed(2)}%</span>
                </Tooltip>
            </Typography>
        </AccordionSummary>
        <AccordionDetails>
            {range.transitions.map(t => <TransitionDisplay transition={t} />)}
        </AccordionDetails>
    </Accordion>

}

interface TransitionProps {
    transition: TransitionPoint;
}

const TransitionDisplay = (props: TransitionProps) => {
    const { transition } = props;
    return <Accordion>
        <AccordionSummary
            expandIcon={<ExpandMoreIcon />}
            aria-controls="panel1a-content"
            id="panel1a-header"
        >
            <Typography>
                <span>{transition.testId} {transition.variantHash}</span>
                <span style={{ opacity: 0.75, fontSize: '80%', display: 'inline-block', padding: '0 50px' }}>{transition.startPosition}..{transition.endPosition}</span>
            </Typography>
        </AccordionSummary>
        <AccordionDetails>
            <table>
                <thead>
                    <tr>
                        <th></th>
                        <th>Commit Position</th>
                        <th>Confidence</th>
                        <th>Unexpected Results</th>
                        <th>Expected Results</th>
                    </tr>
                </thead>
                <tbody>
                    {transition.commits.map((c, i, a) => <CommitDisplay commit={c} previousCommit={i < a.length ? a[i + 1] : undefined} />)}
                </tbody>
            </table>
        </AccordionDetails>
    </Accordion>
}

interface CommitProps {
    commit: TransitionPointCommit;
    previousCommit?: TransitionPointCommit;
}

const CommitDisplay = (props: CommitProps) => {
    const { commit, previousCommit } = props;
    return <tr style={{ opacity: commit.pValue < 0.05 ? 1 - commit.pValue * 10 : 0.5 }}>
        <td></td>
        <td><a href={`http://crrev.com/${commit.commitPosition}`}>{commit.commitPosition}</a> {previousCommit ? <a href={`https://test-results.appspot.com/revision_range?start=${previousCommit.commitPosition}&end=${commit.commitPosition}`}>range</a> : null}</td>
        <td>{commit.pValue < 0.05 ? <>{((1 - commit.pValue) * 100).toFixed(2)}%</> : null}</td>
        <td>{commit.numUnexpectedInCluster || 0}/{commit.numUnexpected || 0}</td>
        <td>{commit.numExpected || 0}</td>
    </tr>;
}

// const assignVariantIndices = (transitionPoints: TransitionPoint[]): {[testAndHash: string]: number} => {
//     const indices: {[testAndHash: string]: number} = [];
//     let currentIndex = 0;
// }

// interface Commit {
//     position: string; // int64 as string
//     variants: (CommitVariant|null)[];
// }
// interface CommitVariant {
//     pValue: number;
//     numExpected: number;
//     numUnexpected: number;
//     numUnexpectedInCluster: number;
// }

// const groupByCommit = (transitionPoints: TransitionPoint[], variantIndex: {[testAndHash: string]: number}): Commit[] => {
//     const commits: {[position: string]: Commit} = {};
//     for (const p of transitionPoints) {
//         const variantKey = p.testId + p.variantHash;
//         for (const c of p.commits) {
//             let current = commits[c.commitPosition];
//             if (!current) {
//                 current = {position: c.commitPosition, variants: Object.keys(variantIndex).map(_ => null)};
//                 commits[c.commitPosition] = current;
//             }
//             current.variants[variantIndex[variantKey]] = {
//                 pValue: c.pValue,
//                 numExpected: c.numExpected,
//                 numUnexpected: c.numUnexpected,
//                 numUnexpectedInCluster: c.numUnexpectedInCluster,
//             }
//         }
//     }
//     const positions = Object.keys(commits);
//     positions.sort();
//     return positions.map(p => commits[p]);
// }

interface Range {
    maxStartPosition: string;
    minStartPosition: string;
    maxEndPosition: string;
    minEndPosition: string;
    bestPosition: string;
    transitions: TransitionPoint[];
}

const overlappingRanges = (transitionPoints: TransitionPoint[]): Range[] => {
    const ranges: Range[] = [];
    for (const t of transitionPoints) {
        let found = false;
        for (const r of ranges) {
            if ((t.startPosition >= r.minStartPosition && t.startPosition <= r.maxEndPosition) ||
                (t.endPosition >= r.minStartPosition && t.endPosition >= r.maxEndPosition)) {
                found = true;
                r.transitions.push(t);
                if (t.startPosition < r.minStartPosition) {
                    r.minStartPosition = t.startPosition;
                }
                if (t.startPosition > r.maxStartPosition) {
                    r.maxStartPosition = t.startPosition;
                }
                if (t.endPosition < r.minEndPosition) {
                    r.minEndPosition = t.endPosition;
                }
                if (t.endPosition > r.maxEndPosition) {
                    r.maxEndPosition = t.endPosition;
                }
                break;
            }
        }
        if (!found) {
            ranges.push({
                minStartPosition: t.startPosition,
                maxStartPosition: t.startPosition,
                minEndPosition: t.endPosition,
                maxEndPosition: t.endPosition,
                bestPosition: '',
                transitions: [t],
            });
        }
    }
    ranges.forEach(r => r.transitions.sort((a, b) => a.pValue - b.pValue));
    ranges.forEach(r => {
        r.bestPosition = r.transitions[0].commits.filter(c => c.pValue == r.transitions[0].pValue)?.[0].commitPosition;
    });
    ranges.sort((a, b) => -a.maxStartPosition.localeCompare(b.maxStartPosition));
    return ranges;
}
export default TransitionsTab;
