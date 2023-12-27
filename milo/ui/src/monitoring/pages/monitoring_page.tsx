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

import { RecoverableErrorBoundary } from "@/common/components/error_handling";
import React, { Fragment, useState } from 'react';

import { Accordion, AccordionDetails, AccordionSummary, Alert, Chip, CircularProgress, Divider, IconButton, InputAdornment, Menu, MenuItem, Snackbar, Table, TableBody, TableCell, TableHead, TableRow, TextField, Tooltip, Typography } from '@mui/material';
import { CacheProvider } from '@emotion/react';
import { AlertBuilderJson, AlertJson, AnnotationJson, BugQueueJson, BugJson, TreeJson, BugId, AlertResponseJson } from '@/monitoring/util/server_json';
import BugReportIcon from '@mui/icons-material/BugReport';
import { ReasonSection } from '@/monitoring/components/reason_section/reason_section';
import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import ChevronRightIcon from '@mui/icons-material/ChevronRight';
import NotificationsPausedIcon from '@mui/icons-material/NotificationsPaused';
import NotificationsIcon from '@mui/icons-material/Notifications';
import SearchIcon from '@mui/icons-material/Search';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { FileBugDialog } from '@/monitoring/components/file_bug_dialog/file_bug_dialog';
import { LuciBisectionResultSection } from '@/monitoring/components/luci_bisection_result/luci_bisection_result';
import { linkBug, unlinkBug } from '@/monitoring/util/bug_annotations';
import { useAuthState, useGetAccessToken } from "@/common/components/auth_state_provider";
import { AlertsClientImpl, ListAlertsRequest } from "@/proto/infra/appengine/sheriff-o-matic/proto/v1/alerts.pb";
import { usePrpcQuery } from "@/common/hooks/prpc_query";
import { useParams } from "react-router-dom";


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

interface BugMenuProps {
    anchorEl: HTMLElement | null;
    onClose: () => void;
    alerts: AlertJson[];
    tableProps: AlertTableProps;
}
// TODO: Dialog to confirm multiple alert bug linking
// TODO: Unlink before linking to another bug + dialog to confirm it
const BugMenu = ({ anchorEl, onClose, alerts, tableProps }: BugMenuProps) => {
    const [linkBugOpen, setLinkBugOpen] = useState(false);
    const [saving, setSaving] = useState<null | 'saving' | 'saved'>(null);
    const open = Boolean(anchorEl) && !linkBugOpen;
    const { tree, bugs, alertBugs } = tableProps;
    const queryClient = useQueryClient();

    const isLinkedToBugs = alerts.filter(a => alertBugs[a.key]?.length > 0).length > 0;

    const linkBugMutation = useMutation({
        mutationFn: (bug: string) => {
            return linkBug(tree, alerts, bug)
        },
        onSuccess: () => queryClient.invalidateQueries(['annotations']),
    });
    const unlinkBugMutation = useMutation({
        mutationFn: () => {
            const promises: Promise<any>[] = []
            for (const alert of alerts) {
                promises.push(unlinkBug(tree, alert, alertBugs[alert.key]));
            }
            return Promise.all(promises);
        },
        onSuccess: () => queryClient.invalidateQueries(['annotations']),
    });
    return <>
        <Menu
            id="basic-menu"
            anchorEl={anchorEl}
            open={open}
            onClose={onClose}>
            {isLinkedToBugs ?
                <>
                    <MenuItem onClick={e => {
                        e.stopPropagation();
                        unlinkBugMutation.mutateAsync().finally(() => onClose());
                    }}>Unlink bug {alerts.length != 1 && 'from all alerts'}</MenuItem>
                    <Divider />
                </> : null}
            {bugs.map(bug => <MenuItem key={bug.link} onClick={e => {
                e.stopPropagation();
                linkBugMutation.mutateAsync(`${bug.number}`).finally(() => onClose());
            }}>{bug.summary}</MenuItem>)}
            <Divider />
            <MenuItem onClick={e => { e.stopPropagation(); setLinkBugOpen(true); }}>Create bug...</MenuItem>
        </Menu>
        <FileBugDialog alerts={alerts} tree={tree} open={linkBugOpen} onClose={() => { setLinkBugOpen(false); onClose(); }} />
        <Snackbar open={linkBugMutation.isError}>
            <Alert severity="error">Error saving bug links: {linkBugMutation.error as string}</Alert>
        </Snackbar>
    </>;

}

interface ShadowTooltipProps {
    title: NonNullable<React.ReactNode>;
    children: React.ReactElement;
}

// A Tooltip that (should) display correctly when used in shadow DOM.
const ShadowTooltip = ({ title, children }: ShadowTooltipProps) => {
    return <Tooltip title={title}>
        {children}
    </Tooltip>;
    // This should work, but doesn't... leaving in to debug in a later CL.
    // const shadowCache = useContext(EmotionCacheContext);
    // return <CacheProvider value={modalCache}>
    //     <Tooltip title={title}>
    //         <CacheProvider value={shadowCache}>
    //             {children}
    //         </CacheProvider>
    //     </Tooltip>
    // </CacheProvider>
}
const chromiumTrees = ['chromium', 'chromium.gpu', 'chromium.perf', 'chrome_browser_release'];
const isChromiumTree = (tree: string): boolean =>
    chromiumTrees.indexOf(tree) != -1;
const stepRe = /Step \"([^\"]*)/;
interface BuilderItemProps {
    alert: AlertJson;
    tableProps: AlertTableProps;
    builder: AlertBuilderJson;
    expanded: boolean;
    onExpand: () => void;
}
export const BuilderItem = ({ alert, builder, expanded, onExpand, tableProps }: BuilderItemProps) => {
    const [anchorEl, setAnchorEl] = React.useState<null | HTMLElement>(null);
    const failureCount = builder.first_failure_build_number == 0 ?
        undefined :
        builder.latest_failure_build_number - builder.first_failure_build_number + 1;
    const step = stepRe.exec(alert.title)?.[1];
    const snoozed = false;
    const numTestFailures = alert.extension?.reason?.num_failing_tests || 0;
    const firstTestFailureName = shortTestName(alert.extension?.reason?.tests?.[0].test_name);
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
            <a href={builder.first_failure_url} target="_blank" onClick={e => e.stopPropagation()}>{builder.first_failure_build_number}</a>
            {builder.latest_failure_build_number != builder.first_failure_build_number ? <>
                {' - '}
                <a href={builder.latest_failure_url} target="_blank" onClick={e => e.stopPropagation()}>{builder.latest_failure_build_number}</a>
            </> : null}
        </TableCell>
        <TableCell>
            <a href={builder.first_failure_url + '/blamelist'} target="_blank" onClick={e => e.stopPropagation()}>
                {builder.first_failing_rev?.commit_position && builder.last_passing_rev?.commit_position ?
                    <>
                        {builder.first_failing_rev?.commit_position - builder.last_passing_rev?.commit_position} CL
                        {builder.first_failing_rev?.commit_position - builder.last_passing_rev?.commit_position > 1 && 's'}
                    </> :
                    'Blamelist'}
            </a>
        </TableCell>
        <TableCell>
            <div style={{ display: 'flex' }}>
                <ShadowTooltip title="Link bug">
                    <IconButton onClick={e => { e.stopPropagation(); setAnchorEl(e.currentTarget); }}><BugReportIcon /></IconButton>
                </ShadowTooltip>
                <BugMenu tableProps={tableProps} anchorEl={anchorEl} onClose={() => setAnchorEl(null)} alerts={[alert]} />

                <ShadowTooltip title="Snooze alert for 60 minutes">
                    <IconButton onClick={e => e.stopPropagation()}>{snoozed ? <NotificationsIcon /> : <NotificationsPausedIcon />}</IconButton>
                </ShadowTooltip>
            </div>
        </TableCell>
    </TableRow >;
}

interface AlertDetailsProps {
    tree: TreeJson;
    alert: AlertJson;
}

const AlertDetails = ({ alert, tree }: AlertDetailsProps) => {
    return <TableRow sx={{ backgroundColor: '#fafafc' }}>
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

const AlertTable = (props: AlertTableProps) => {
    const { tree, alerts, bugs, alertBugs } = props;
    if (!alerts) {
        return null;
    }
    const [anchorEl, setAnchorEl] = React.useState<null | HTMLElement>(null);
    const [expanded, setExpanded] = useState({} as { [alert: string]: boolean });
    const [expandAll, setExpandAll] = useState(false);
    const toggleExpandAll = () => {
        const newValue = !expandAll;
        const copy = { ...expanded };
        alerts?.forEach(alert => {
            copy[alert.key] = newValue;
        });
        setExpandAll(newValue);
        setExpanded(copy);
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
                        <ShadowTooltip title="Link bug to ALL alerts">
                            <IconButton onClick={e => { e.stopPropagation(); setAnchorEl(e.currentTarget); }}><BugReportIcon /></IconButton>
                        </ShadowTooltip>
                        <BugMenu anchorEl={anchorEl} onClose={() => setAnchorEl(null)} alerts={alerts} tableProps={props} />
                        <ShadowTooltip title="Snooze ALL alerts for 60 minutes">
                            <IconButton onClick={e => e.stopPropagation()}><NotificationsPausedIcon /></IconButton>
                        </ShadowTooltip>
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
                            <BuilderItem
                                alert={alert}
                                builder={builder}
                                expanded={expanded[alert.key]}
                                onExpand={() => {
                                    const copy = { ...expanded };
                                    copy[alert.key] = !copy[alert.key];
                                    setExpanded(copy);
                                }}
                                tableProps={props} />
                            {expanded[alert.key] && <AlertDetails tree={tree} alert={alert} key={alert.key + builder.name} />}
                        </Fragment>;
                    })}
                </Fragment>;
            })}
        </TableBody>
    </Table>
}

interface AlertGroupProps {
    tree: TreeJson;
    alerts: AlertJson[];
    groupName: string;
    groupDescription: string;
    defaultExpanded: boolean;
    bugs: Bug[];
    alertBugs: { [alertKey: string]: BugId[] };
}
export const AlertGroup = ({ tree, alerts, groupName, groupDescription, defaultExpanded, bugs, alertBugs }: AlertGroupProps) => {
    return <Accordion defaultExpanded={defaultExpanded}>
        <AccordionSummary expandIcon={<ExpandMoreIcon />}>
            <Typography>
                <ShadowTooltip title={`There are ${alerts ? alerts.length : 0} ${groupName} not linked to any bugs`} >
                    <Chip
                        sx={{ marginRight: '8px' }}
                        label={alerts ? alerts.length : 0}
                        variant="outlined"
                        color={alerts && alerts.length > 0 ? 'primary' : undefined} />
                </ShadowTooltip>
                {' '}{groupName} <small style={{ opacity: '50%' }}>{groupDescription}</small>
            </Typography>
        </AccordionSummary>
        <AccordionDetails>
            {alerts.length > 1 ?
                <AlertTable alertBugs={alertBugs} alerts={alerts} tree={tree} bugs={bugs} /> :
                <Typography sx={{ opacity: '50%' }}>No alerts are currently in the {groupName} group.</Typography>
            }
        </AccordionDetails>
    </Accordion>;
}

const filterAlerts = (alerts: AlertJson[], filter: string): AlertJson[] => {
    if (filter === '') {
        return alerts;
    }
    const re = new RegExp(filter);
    return alerts.filter(alert => {
        if (alert.extension.builders.filter(b =>
            re.test(b.bucket) ||
            re.test(b.builder_group) ||
            re.test(b.name)).length > 0) {
            return true;
        }
        if (alert.extension.reason?.tests?.filter(t =>
            re.test(t.test_id) ||
            re.test(t.test_id)).length > 0) {
            return true;
        }
        return re.test(alert.title) || re.test(alert.extension.reason?.step);
    });
}

interface BugGroupProps {
    bug: Bug;
    alerts: AlertJson[];
    tree: TreeJson;
    bugs: Bug[];
    alertBugs: { [alertKey: string]: BugId[] };
}

const BugGroup = ({ bug, alerts, tree, bugs, alertBugs }: BugGroupProps) => {
    return <>
        <Accordion defaultExpanded={false}>
            <AccordionSummary expandIcon={<ExpandMoreIcon />}>
                <div style={{ display: 'flex', justifyContent: 'space-between', width: '100%' }}>
                    <Typography sx={{ flexShrink: '1' }}>
                        <ShadowTooltip title={`There are ${alerts ? alerts.length : 0} alerts linked to this bug`}>
                            <Chip
                                sx={{ marginRight: '8px' }}
                                label={alerts ? alerts.length : 0}
                                variant="outlined"
                                color={alerts && alerts.length > 0 ? 'primary' : undefined} />
                        </ShadowTooltip>
                        {/* TODO: copy button because can't highlight the text here. */}
                        {' '}<a href={bug.link} style={{ textDecoration: 'none' }}>crbug.com/{bug.number}</a>
                        {' '}{bug.summary !== undefined ? bug.summary : <span style={{ opacity: '50%' }}>Unable to read bug information, please add the "{tree.bug_queue_label}" label to the bug.</span>}
                        {' '}{bug.labels.map(l => <small key={l} style={{ opacity: '50%' }}> {l} </small>)}
                    </Typography>
                    <Typography sx={{ flexShrink: '0' }}>
                        {bug.status !== undefined ? <Chip label={<small>{bug.status}</small>} variant="outlined" /> : null}
                        {bug.priority !== undefined ?
                            <Chip
                                sx={{ marginLeft: '8px' }}
                                label={`P${bug.priority}`}
                                variant={bug.priority == 0 ? 'filled' : 'outlined'}
                                color={bug.priority < 2 ? 'primary' : undefined}
                            /> : null}
                    </Typography>
                </div>
            </AccordionSummary>
            <AccordionDetails>
                {alerts && alerts.length ?
                    <AlertTable alertBugs={alertBugs} alerts={alerts} tree={tree} bugs={bugs} /> :
                    <>
                        <Typography sx={{ opacity: '50%' }}>No alerts are currently linked to this bug.</Typography>
                        <Typography sx={{ opacity: '50%' }}>
                            To link an alert, click the
                            <IconButton onClick={e => e.stopPropagation()}>
                                <BugReportIcon />
                            </IconButton>
                            icon on the right of the alert.
                        </Typography>
                    </>
                }
            </AccordionDetails>
        </Accordion>
    </>
}

interface AlertsProps {
    tree: TreeJson;
    alerts: AlertJson[] | undefined | null;
    bugQueue: BugQueueJson;
}

const Alerts = ({ tree, alerts, bugQueue }: AlertsProps) => {
    if (!tree || !alerts) {
        return <></>;
    }

    const { data: annotations } = useQuery({
        queryKey: ['annotations', tree.name],
        queryFn: async () => {
            const response = await fetch(`api/v1/annotations/${tree.name}`);
            if (!response.ok) {
                throw new Error(response.statusText);
            }
            const json: AnnotationJson[] = await response.json();
            const annotations: { [key: string]: AnnotationJson } = {};
            json.forEach(annotation => {
                annotations[annotation.key] = annotation;
            });
            return annotations;
        }
    });

    const [filter, setFilter] = useState('');
    const consistentFailures: AlertJson[] = []
    const newFailures: AlertJson[] = []
    const filtered = filterAlerts(alerts, filter);

    const bugs = bugQueue.issues.map(i => bugFromJson(i, bugQueue.extras.priority_field)).sort((a, b) => {
        if (a.priority && b.priority) {
            return a.priority - b.priority
        }
        if (a.priority) {
            return -1;
        }
        if (b.priority) {
            return 1;
        }
        return 0;
    });
    const bugAlertMap: { [bug: string]: AlertJson[] } = {};
    const alertBugs: { [alertKey: string]: BugId[] } = {};
    if (annotations) {
        for (const alert of filtered) {
            const annotation = annotations[alert.key];
            for (const b of annotation?.bugs || []) {
                bugAlertMap[b.id] = bugAlertMap[b.id] || [];
                bugAlertMap[b.id].push(alert);
                alertBugs[alert.key] = alertBugs[alert.key] || [];
                alertBugs[alert.key].push(b);
            }
        }
    }
    for (const bug of Object.keys(bugAlertMap)) {
        if (bugs.filter(b => b.number == bug).length == 0) {
            bugs.push(bugFromId(bug));
        }
    }
    for (const alert of filtered) {
        if (alertBugs[alert.key]) {
            continue;
        }
        const builder = alert.extension?.builders?.[0];
        const failureCount = builder && builder.first_failure_build_number == 0 ? undefined : builder.latest_failure_build_number - builder.first_failure_build_number + 1;
        const isNewFailure = failureCount === 1;
        if (isNewFailure) {
            newFailures.push(alert);
        } else {
            consistentFailures.push(alert);
        }
    }
    return <>
        <TextField
            id="input-with-icon-textfield"
            placeholder="Filter Alerts and Bugs"
            InputProps={{
                startAdornment: (
                    <InputAdornment position="start">
                        <SearchIcon />
                    </InputAdornment>
                ),
            }}
            variant="outlined"
            fullWidth
            value={filter}
            onChange={e => setFilter(e.target.value)}
        />
        <AlertGroup groupName={'Consistent Failures'} alertBugs={alertBugs} alerts={consistentFailures} tree={tree} groupDescription="Failures that have occurred at least 2 times in a row and are not linked with a bug" defaultExpanded={true} bugs={bugs} />
        <AlertGroup groupName={'New Failures'} alertBugs={alertBugs} alerts={newFailures} tree={tree} groupDescription="Failures that have only been seen once and are not linked with a bug" defaultExpanded={false} bugs={bugs} />

        <Typography variant='h6' sx={{ margin: '24px 0 8px' }}>Bugs</Typography>
        {/* TODO: Get hotlist name */}
        {bugs.length == 0 ? 
            <Typography>There are currently no bugs in the hotlist.</Typography>: null}
        {bugs.map(bug => {
            const numAlerts = bugAlertMap[bug.number]?.length || 0;
            if (filter != '' && numAlerts == 0) {
                return null;
            }
            return <BugGroup key={bug.link} bug={bug} alertBugs={alertBugs} alerts={bugAlertMap[bug.number]} tree={tree} bugs={bugs} />;
        })}
        {filter != '' && Object.keys(bugAlertMap).length == 0 && <Typography>No alerts associated with bugs match your search filter, try changing or removing the search filter.</Typography>}
    </>
}
interface Bug {
    number: string;
    link: string;
    summary: string | undefined;
    priority: number | undefined;
    status: string | undefined;
    labels: string[];
}

const bugFromJson = (bug: BugJson, priorityField: string): Bug => {
    // TODO: Make this work for other projects and buganizer.
    const queueLabel = 'Sheriff-Chromium';
    const number = /[0-9]+/.exec(bug.name)?.[0] || '';
    return {
        number: number,
        link: `https://crbug.com/${number}`,
        summary: bug.summary,
        priority: parseInt(bug.field_values.filter(f => f.field == priorityField)?.[0]?.value),
        status: bug.status.status,
        labels: bug.labels.map(l => l.label).filter(l => l != queueLabel),
    };
}

const bugFromId = (bug: string): Bug => {
    // TODO: Make this work for other projects and buganizer.
    return {
        number: bug,
        labels: [],
        link: `https://crbug.com/${bug}`,
        priority: undefined,
        status: undefined,
        summary: undefined,
    }
};

const trees: TreeJson[] = [
    { "name": "android", "display_name": "Android", "bug_queue_label": "sheriff-android", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "angle", "display_name": "Angle", "default_monorail_project_name": "angleproject", "bb_project_filter": "" },
    { "name": "chrome_browser_release", "display_name": "Chrome Browser Release", "bug_queue_label": "sheriff-chrome-release", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "chromeos", "display_name": "Chrome OS", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "chromium", "display_name": "Chromium", "bug_queue_label": "sheriff-chromium", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "chromium.clang", "display_name": "Chromium Clang", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "chromium.fuzz", "display_name": "Chromium Fuzz", "bb_project_filter": "" },
    { "name": "chromium.gpu", "display_name": "Chromium GPU", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "chromium.perf", "display_name": "Chromium Perf", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "dawn", "display_name": "Dawn", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "fuchsia", "display_name": "Fuchsia", "bug_queue_label": "sheriff-fuchsia", "default_monorail_project_name": "fuchsia", "bb_project_filter": "turquoise" },
    { "name": "ios", "display_name": "iOS", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
    { "name": "lacros_skylab", "display_name": "Lacros Skylab", "default_monorail_project_name": "chromium", "bb_project_filter": "" },
];
export const MonitoringPage = () => {
    const { tree: treeName } = useParams();
    if (!treeName) {
        // The page should always be mounted to a path where bbid is set.
        throw new Error('invariant violated: tree should be set');
    }
    const tree = trees.filter(t => t.name == treeName)?.[0];
    const alerts = usePrpcQuery({
        host: SETTINGS.sheriffOMatic.host,
        ClientImpl: AlertsClientImpl,
        method: 'ListAlerts',
        request: ListAlertsRequest.fromPartial({
            parent: `trees/${treeName}`
        }),
    });
    if (alerts.isLoading) {
        return <CircularProgress />
    }
    if (alerts.isError) {
        throw alerts.error;
    }
    const emptyBugQueue = {issues: [], extras:{priority_field: ''}};
    return <Alerts alerts={alerts.data.alerts.map(a => JSON.parse(a.alertJson) as AlertJson)} tree={tree} bugQueue={emptyBugQueue} />;
}

export const element = (
    // See the documentation for `<LoginPage />` for why we handle error this way.
    <RecoverableErrorBoundary key="monitoring-page">
        <MonitoringPage />
    </RecoverableErrorBoundary>
);
