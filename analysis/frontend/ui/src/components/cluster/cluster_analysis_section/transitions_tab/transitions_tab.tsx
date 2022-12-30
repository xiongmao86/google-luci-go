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

import React, { useContext, useState } from 'react';

import CircularProgress from '@mui/material/CircularProgress';
import Grid from '@mui/material/Grid';
import TabPanel from '@mui/lab/TabPanel';
// import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
// import Typography from '@mui/material/Typography';
import PanelHeading from '@/components/headings/panel_heading/panel_heading';

import LoadErrorAlert from '@/components/load_error_alert/load_error_alert';
import { ClusterContext } from '../../cluster_context';
import useFetchTransitions from '@/hooks/use_fetch_transitions';
import { TransitionPoint } from '@/services/cluster';
import { Tooltip } from '@mui/material';
// import Accordion from '@mui/material/Accordion';
// import AccordionSummary from '@mui/material/AccordionSummary';
// import AccordionDetails from '@mui/material/AccordionDetails';
// import Tooltip from '@mui/material/Tooltip';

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
    // const ranges = overlappingRanges(props.transitions);
    const [hiddenVariants, setHiddenVariants] = useState([] as number[])
    const variants = extractVariants(props.transitions);
    const commits = groupByCommit(props.transitions, variants);
    const focusCommit = (commit: Commit) => {
        if (hiddenVariants.length > 0) {
            setHiddenVariants([]);
            return;
        }
        const hidden: number[] = []
        for (let i = 0; i < commit.variants.length; i++) {
            if (!commit.variants[i]) {
                hidden.push(i);
            }
        }
        setHiddenVariants(hidden);
    }
    const visibleVariants: (Variant | null)[] = variants;
    hiddenVariants.forEach(i => {visibleVariants[i] = null;});
    return <>
        {commits.map((commit, i) => <CommitRow key={commit.position} focusCommit={focusCommit} commit={commit} previousCommit={commits[(i + 1) < commits.length ? i + 1 : i]} variants={visibleVariants} />)}
        {/* <pre>{JSON.stringify(commits, null, 2)}</pre> */}
        {/* {ranges.map(range => <RangeDisplay range={range} />)} */}
    </>
}

interface CommitRowProps {
    commit: Commit;
    previousCommit: Commit;
    variants: (Variant | null)[];
    focusCommit: (commit: Commit)=>void;
}
const CommitRow = (props: CommitRowProps) => {
    const { commit, previousCommit, variants } = props;
    const rowVisible = variants.filter((v, i)=>v && commit.variants[i]).length > 0;
    if (!rowVisible) {
        return null;
    }
    const minPValue = Math.min(...commit.variants.map(v => v?.pValue || 1));
    const variantTooltipTitle = <table>
        <thead>
            <tr>
                <th>Test</th>
                <th>Unexpected in cluster</th>
                <th>All Unexpected</th>
                <th>Expected</th>
            </tr>
        </thead>
        <tbody>
            {commit.variants.map((v, i) => (v && variants[i]) ? <tr>
                <td>{variants[i]?.testId}</td>
                <td>{v.numUnexpectedInCluster || 0}</td>
                <td>{v.numUnexpected || 0}</td>
                <td>{v.numExpected || 0}</td>
            </tr> : null).filter(s => s)}
        </tbody>
    </table>;
    const graphic = commit.variants.map((v, i) => variants[i] ? <StatusLineSegment key={variants[i]!.testId + variants[i]!.variantHash} variant={v} /> : null);
    return <div style={{ display: 'flex' }} className="commit-row">
        <Tooltip title={<React.Fragment>{variantTooltipTitle}</React.Fragment>} style={{ height: '1.5em' }}><span onClick={() => props.focusCommit(commit)}>{graphic}</span></Tooltip>{' '}
        <div style={{ padding: '0 10px', opacity: minPValue < 0.05 ? 1 - minPValue * 10 : 0.5 }}>
            <a target="_blank" href={`https://test-results.appspot.com/revision_range?start=${previousCommit.position}&end=${commit.position}`}>{commit.position}</a>
        </div>
    </div>;

}

interface StatusLineSegmentProps {
    variant: CommitVariant | null;
}

const StatusLineSegment = (props: StatusLineSegmentProps) => {
    const v = props.variant;
    if (v === null) {
        return lineSegment(1, '#aaa');
    } else if (v.numUnexpectedInCluster > 0) {
        return lineSegment(5, '#d23a2d');
    } else if (v.numUnexpected > 0) {
        return lineSegment(3, '#ffc9c5');
    } else {
        return lineSegment(3, '#169c16');
    }
    return <></>
}

const lineSegment = (width: number, color: string) => {
    return <svg viewBox="0 0 9 1" xmlns="http://www.w3.org/2000/svg" style={{ width: '9px', height: '1.5em' }}>
        <rect x={(9 - width) / 2} y="-50" width={width} height="100" fill={color} />
    </svg>
}
// interface RangeProps {
//     range: Range;
// }

// const RangeDisplay = (props: RangeProps) => {
//     const { range } = props;
//     return <Accordion>
//         <AccordionSummary
//             expandIcon={<ExpandMoreIcon />}
//             aria-controls="panel1a-content"
//             id="panel1a-header"
//         >
//             <Typography>
//                 {/* {range.bestPosition} */}
//                 <span style={{ opacity: 1 }}>{range.minStartPosition}..{range.maxEndPosition}</span>
//                 <Tooltip title="Confidence (1 - P value)">
//                     <span style={{ opacity: 0.75, fontSize: '80%', display: 'inline-block', padding: '0 50px' }}>{((1 - range.transitions?.[0]?.pValue) * 100).toFixed(2)}%</span>
//                 </Tooltip>
//             </Typography>
//         </AccordionSummary>
//         <AccordionDetails>
//             {range.transitions.map(t => <TransitionDisplay transition={t} />)}
//         </AccordionDetails>
//     </Accordion>

// }

// interface TransitionProps {
//     transition: TransitionPoint;
// }

// const TransitionDisplay = (props: TransitionProps) => {
//     const { transition } = props;
//     return <Accordion>
//         <AccordionSummary
//             expandIcon={<ExpandMoreIcon />}
//             aria-controls="panel1a-content"
//             id="panel1a-header"
//         >
//             <Typography>
//                 <span>{transition.testId} {transition.variantHash}</span>
//                 <span style={{ opacity: 0.75, fontSize: '80%', display: 'inline-block', padding: '0 50px' }}>{transition.startPosition}..{transition.endPosition}</span>
//             </Typography>
//         </AccordionSummary>
//         <AccordionDetails>
//             <table>
//                 <thead>
//                     <tr>
//                         <th></th>
//                         <th>Commit Position</th>
//                         <th>Confidence</th>
//                         <th>Unexpected Results</th>
//                         <th>Expected Results</th>
//                     </tr>
//                 </thead>
//                 <tbody>
//                     {transition.commits.map((c, i, a) => <CommitDisplay commit={c} previousCommit={i < a.length ? a[i + 1] : undefined} />)}
//                 </tbody>
//             </table>
//         </AccordionDetails>
//     </Accordion>
// }

// interface CommitProps {
//     commit: TransitionPointCommit;
//     previousCommit?: TransitionPointCommit;
// }

// const CommitDisplay = (props: CommitProps) => {
//     const { commit, previousCommit } = props;
//     return <tr style={{ opacity: commit.pValue < 0.05 ? 1 - commit.pValue * 10 : 0.5 }}>
//         <td></td>
//         <td><a href={`http://crrev.com/${commit.commitPosition}`}>{commit.commitPosition}</a> {previousCommit ? <a href={`https://test-results.appspot.com/revision_range?start=${previousCommit.commitPosition}&end=${commit.commitPosition}`}>range</a> : null}</td>
//         <td>{commit.pValue < 0.05 ? <>{((1 - commit.pValue) * 100).toFixed(2)}%</> : null}</td>
//         <td>{commit.numUnexpectedInCluster || 0}/{commit.numUnexpected || 0}</td>
//         <td>{commit.numExpected || 0}</td>
//     </tr>;
// }

const extractVariants = (transitionPoints: TransitionPoint[]): Variant[] => {
    const variants: Variant[] = [];
    const seen: { [testAndHash: string]: boolean } = {};
    for (const p of transitionPoints) {
        const variantKey = p.testId + p.variantHash;
        if (!seen[variantKey]) {
            seen[variantKey] = true;
            variants.push({testId: p.testId, variantHash: p.variantHash});
        }
    }
    return variants;
}

interface Variant {
    testId: string;
    variantHash: string;
}

interface Commit {
    position: string; // int64 as string
    variants: (CommitVariant | null)[];
}
interface CommitVariant {
    pValue: number;
    numExpected: number;
    numUnexpected: number;
    numUnexpectedInCluster: number;
}

const groupByCommit = (transitionPoints: TransitionPoint[], variants: Variant[]): Commit[] => {
    const commits: { [position: string]: Commit } = {};
    const variantIndices: {[testAndHash: string]: number} = {};
    for (let i = 0; i < variants.length; i++) {
        variantIndices[variants[i].testId+variants[i].variantHash] = i;
    }
    for (const p of transitionPoints) {
        const variantKey = p.testId + p.variantHash;
        for (const c of p.commits) {
            let current = commits[c.commitPosition];
            if (!current) {
                current = { position: c.commitPosition, variants: variants.map(_ => null) };
                commits[c.commitPosition] = current;
            }
            current.variants[variantIndices[variantKey]] = {
                pValue: c.pValue,
                numExpected: c.numExpected,
                numUnexpected: c.numUnexpected,
                numUnexpectedInCluster: c.numUnexpectedInCluster,
            }
        }
    }
    const positions = Object.keys(commits);
    positions.sort().reverse();
    return positions.map(p => commits[p]);
}

// interface Range {
//     maxStartPosition: string;
//     minStartPosition: string;
//     maxEndPosition: string;
//     minEndPosition: string;
//     bestPosition: string;
//     transitions: TransitionPoint[];
// }

// const overlappingRanges = (transitionPoints: TransitionPoint[]): Range[] => {
//     const ranges: Range[] = [];
//     for (const t of transitionPoints) {
//         let found = false;
//         for (const r of ranges) {
//             if ((t.startPosition >= r.minStartPosition && t.startPosition <= r.maxEndPosition) ||
//                 (t.endPosition >= r.minStartPosition && t.endPosition >= r.maxEndPosition)) {
//                 found = true;
//                 r.transitions.push(t);
//                 if (t.startPosition < r.minStartPosition) {
//                     r.minStartPosition = t.startPosition;
//                 }
//                 if (t.startPosition > r.maxStartPosition) {
//                     r.maxStartPosition = t.startPosition;
//                 }
//                 if (t.endPosition < r.minEndPosition) {
//                     r.minEndPosition = t.endPosition;
//                 }
//                 if (t.endPosition > r.maxEndPosition) {
//                     r.maxEndPosition = t.endPosition;
//                 }
//                 break;
//             }
//         }
//         if (!found) {
//             ranges.push({
//                 minStartPosition: t.startPosition,
//                 maxStartPosition: t.startPosition,
//                 minEndPosition: t.endPosition,
//                 maxEndPosition: t.endPosition,
//                 bestPosition: '',
//                 transitions: [t],
//             });
//         }
//     }
//     ranges.forEach(r => r.transitions.sort((a, b) => a.pValue - b.pValue));
//     ranges.forEach(r => {
//         r.bestPosition = r.transitions[0].commits.filter(c => c.pValue == r.transitions[0].pValue)?.[0].commitPosition;
//     });
//     ranges.sort((a, b) => -a.maxStartPosition.localeCompare(b.maxStartPosition));
//     return ranges;
// }
export default TransitionsTab;
