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

import React, { Fragment, useState } from 'react';

import { IconButton, Table, TableBody, TableCell, TableHead, TableRow, Tooltip } from '@mui/material';
import { AlertBuilderJson, AlertJson, TreeJson, BugId, Bug } from '@/monitoring/util/server_json';
import BugReportIcon from '@mui/icons-material/BugReport';
import { ReasonSection } from '@/monitoring/components/reason_section/reason_section';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import NotificationsPausedIcon from '@mui/icons-material/NotificationsPaused';
import NotificationsIcon from '@mui/icons-material/Notifications';
import { LuciBisectionResultSection } from '@/monitoring/components/luci_bisection_result/luci_bisection_result';
import { BugMenu } from "@/monitoring/components/alert_table/bug_menu";

// shortTestName applies various heuristics to try to get the best test name in less than 80 characters.
const shortTestName = (name: string | null | undefined): string | undefined => {
    if (!name) {
        return undefined;
    }
    const parts = name.split('/');
    let short = parts.pop();
    while (parts.length && short && short.length < 5) {
        short = parts.pop() + '/' + short;
    }
    if (short && short?.length <= 80) {
        return short;
    }
    return short?.slice(0, 77) + '...';
}


// stepRE extracts the step name from an alert title.
// TODO: Get this directly rather than parsing it from the string.
const stepRe = /Step \"([^\"]*)/;
interface AlertSummaryRowProps {
    alert: AlertJson;
    builder: AlertBuilderJson;
    expanded: boolean;
    onExpand: () => void;
    tree: TreeJson;
    bugs: Bug[];
    alertBugs: { [alertKey: string]: BugId[] };
}
// An expandable row in the AlertTable containing a summary of a single alert.
export const AlertSummaryRow = ({ alert, builder, expanded, onExpand, tree, bugs, alertBugs }: AlertSummaryRowProps) => {
    const [menuAnchorEl, setMenuAnchorEl] = React.useState<null | HTMLElement>(null);

    const step = stepRe.exec(alert.title)?.[1];
    // TODO: snoozing.
    const snoozed = false;
    const numTestFailures = alert.extension?.reason?.num_failing_tests || 0;
    const firstTestFailureName = shortTestName(alert.extension?.reason?.tests?.[0].test_name);
    const failureCount = builder.first_failure_build_number == 0 ?
        undefined :
        builder.latest_failure_build_number - builder.first_failure_build_number + 1;

    return <TableRow hover onClick={onExpand} sx={{ cursor: 'pointer' }}>
        <TableCell><IconButton>{expanded ? <ExpandMoreIcon /> : <ChevronRightIcon />}</IconButton></TableCell>
        <TableCell><a href={builder.url} target="_blank" onClick={e => e.stopPropagation()}>{builder.name}</a></TableCell>
        <TableCell>
            {step}
            {numTestFailures > 0 &&
                <span style={{ opacity: '0.7' }}>
                    {' '}{firstTestFailureName}
                    {numTestFailures > 1 && <> + {numTestFailures - 1} more</>}
                </span>}
        </TableCell>
        <TableCell>
            {failureCount && <>{failureCount} build{failureCount > 1 && 's'}:{' '}</>}
            {builder.first_failure_url != '' ?
                <a href={builder.first_failure_url} target="_blank" onClick={e => e.stopPropagation()}>{builder.first_failure_build_number}</a> :
                'Unknown'}
            {builder.latest_failure_build_number != builder.first_failure_build_number ? <>
                {' - '}
                <a href={builder.latest_failure_url} target="_blank" onClick={e => e.stopPropagation()}>{builder.latest_failure_build_number}</a>
            </> : null}
        </TableCell>
        <TableCell>
            {builder.first_failure_url == '' ?
                'Unknown' :
                <a href={builder.first_failure_url + '/blamelist'} target="_blank" onClick={e => e.stopPropagation()}>
                    {builder.first_failing_rev?.commit_position && builder.last_passing_rev?.commit_position ?
                        <>
                            {builder.first_failing_rev?.commit_position - builder.last_passing_rev?.commit_position} CL
                            {builder.first_failing_rev?.commit_position - builder.last_passing_rev?.commit_position > 1 && 's'}
                        </> :
                        'Blamelist'}
                </a>
            }
        </TableCell>
        <TableCell>
            <div style={{ display: 'flex' }}>
                <Tooltip title="Link bug">
                    <IconButton onClick={e => { e.stopPropagation(); setMenuAnchorEl(e.currentTarget); }}><BugReportIcon /></IconButton>
                </Tooltip>
                <BugMenu anchorEl={menuAnchorEl} onClose={() => setMenuAnchorEl(null)} alerts={[alert]} tree={tree} bugs={bugs} alertBugs={alertBugs} />

                <Tooltip title="Snooze alert for 60 minutes">
                    <IconButton onClick={e => e.stopPropagation()}>{snoozed ? <NotificationsIcon /> : <NotificationsPausedIcon />}</IconButton>
                </Tooltip>
            </div>
        </TableCell>
    </TableRow >;
}

interface AlertDetailsRowProps {
    tree: TreeJson;
    alert: AlertJson;
}

// A row in the AlertTable showing the details for an alert.  These will only be displayed if the alert is expanded.  They are always shown
// directly below the AlertSummaryRow for the same alert.
const AlertDetailsRow = ({ alert, tree }: AlertDetailsRowProps) => {
    return <TableRow sx={{ backgroundColor: 'var(--block-background-color)' }}>
        <TableCell></TableCell>
        <TableCell colSpan={100}>
            <div style={{ marginBottom: '10px', backgroundColor: '#fff' }}>
                <ReasonSection tree={tree} reason={alert.extension.reason} failure_bbid={''} bugs={[]}></ReasonSection>
                <LuciBisectionResultSection result={alert.extension.luci_bisection_result}></LuciBisectionResultSection>
            </div>
        </TableCell>
    </TableRow>;
}

interface AlertTableProps {
    tree: TreeJson;
    alerts: AlertJson[];
    bugs: Bug[];
    alertBugs: { [alertKey: string]: BugId[] };
}

// An AlertTable shows a list of alerts.  There are usually several on the page at once.
export const AlertTable = ({ tree, alerts, bugs, alertBugs }: AlertTableProps) => {
    if (!alerts) {
        return null;
    }
    const [menuAnchorEl, setMenuAnchorEl] = React.useState<null | HTMLElement>(null);
    const [expanded, setExpanded] = useState({} as { [alert: string]: boolean });
    const [expandAll, setExpandAll] = useState(false);
    const toggleExpandAll = () => {
        setExpanded(Object.fromEntries(alerts.map(a => [a.key, !expandAll])));
        setExpandAll(!expandAll);
    }

    return <Table size='small'>
        <TableHead>
            <TableRow>
                <TableCell><IconButton onClick={toggleExpandAll}>{expandAll ? <ExpandMoreIcon /> : <ChevronRightIcon />}</IconButton></TableCell>
                <TableCell>Failed Builder</TableCell>
                <TableCell>Failed Step</TableCell>
                <TableCell>Failed Builds</TableCell>
                <TableCell>Blamelist</TableCell>
                <TableCell>
                    <div style={{ display: 'flex' }}>
                        <Tooltip title="Link bug to ALL alerts">
                            <IconButton onClick={e => { e.stopPropagation(); setMenuAnchorEl(e.currentTarget); }}><BugReportIcon /></IconButton>
                        </Tooltip>
                        <BugMenu anchorEl={menuAnchorEl} onClose={() => setMenuAnchorEl(null)} alerts={alerts} tree={tree} bugs={bugs} alertBugs={alertBugs} />
                        <Tooltip title="Snooze ALL alerts for 60 minutes">
                            <IconButton onClick={e => e.stopPropagation()}><NotificationsPausedIcon /></IconButton>
                        </Tooltip>
                    </div>
                </TableCell>
            </TableRow>
        </TableHead>
        <TableBody>
            {alerts.map(alert => {
                // There should only be one builder, but we iterate the builders just in case.
                // It will result in some UI weirdness if there are ever more than one builder, but better
                // than not showing data.
                return <Fragment key={alert.key}>
                    {alert.extension.builders.map(builder => {
                        return <Fragment key={builder.name}>
                            <AlertSummaryRow
                                alert={alert}
                                builder={builder}
                                expanded={expanded[alert.key]}
                                onExpand={() => {
                                    const copy = { ...expanded };
                                    copy[alert.key] = !copy[alert.key];
                                    setExpanded(copy);
                                }}
                                tree={tree}
                                bugs={bugs}
                                alertBugs={alertBugs} />
                            {expanded[alert.key] && <AlertDetailsRow tree={tree} alert={alert} key={alert.key + builder.name} />}
                        </Fragment>;
                    })}
                </Fragment>;
            })}
        </TableBody>
    </Table>
}