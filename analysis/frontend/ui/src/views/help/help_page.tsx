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

import './styles.css';

import Container from '@mui/material/Container';
import EditIcon from '@mui/icons-material/Edit';
import FeedbackIcon from '@mui/icons-material/Feedback';

import recentFailuresUrl from './recent_failures.png';
import ruleIdentifiersUrl from './failure_association_rule_identifiers.png';

const HelpPage = () => {
  return (
    <Container maxWidth="xl">
      <h1>Help</h1>
      <h2>Contents</h2>
      <ul>
        <li><a href="#rules">How do I create or modify a failure association rule?</a></li>
        <li><a href="#archive-rule">I no longer need a failure association rule, can I get rid of it?</a></li>
        <li><a href="#new-bug-filed">LUCI Analysis filed a bug. What should I do?</a></li>
        <li><a href="#priority-updated">LUCI Analysis updated the priority of a bug. Why?</a></li>
        <li><a href="#bug-closed">LUCI Analysis automatically closed a bug. Why?</a></li>
        <li><a href="#bug-reopened">LUCI Analysis automatically re-opened a bug. Why?</a></li>
        <li><a href="#combining-issues">I have multiple bugs dealing with the same issue. Can I combine them?</a></li>
        <li><a href="#splitting-issues">My bug is actually dealing with multiple different issues. Can I split it?</a></li>
        <li><a href="#setup">How do I setup LUCI Analysis for my project?</a></li>
        <li><a href="#feedback">I have a problem or feedback. How do I report it?</a></li>
      </ul>
      <h2 id="rules" className="help-question">How do I create or modify a failure association rule?</h2>
      <p>
        Failure association rules define an association between a bug and a set of failures.
        <ul>
          <li><strong>To create a rule</strong>, use the <em>new rule</em> button on the rules page.</li>
          <li><strong>To modify a rule</strong>, from the rules page, click the edit button (<EditIcon />) next to the rule.</li>
        </ul>
      </p>
      <p>
        Failure association rules support a subset of&nbsp;
        <a href="https://cloud.google.com/bigquery/docs/reference/standard-sql/query-syntax">Google Standard SQL syntax</a>&nbsp;
        for boolean expressions, with the following limitations:
        <ul>
          <li>The only valid operators are <em>AND</em>, <em>OR</em>, <em>NOT</em>, =, &lt;&gt;, LIKE and parantheses.</li>
          <li>The only valid function is <a href="https://cloud.google.com/bigquery/docs/reference/standard-sql/functions-and-operators#regexp_contains">REGEXP_CONTAINS</a>.</li>
          <li>The only valid identifiers are <em>test</em> and <em>reason</em>.</li>
          <li>Strings must use double quotes.</li>
        </ul>
        Example: <em>reason LIKE &quot;Check failed: Expected foo, got %&quot; AND test LIKE &quot;MySuite%&quot;</em>.
      </p>
      <p>
        The information queriable via the <em>test</em> and <em>reason</em> identifiers is shown below. (The
        diagram shows a ci.chromium.org build page).
        <img src={ruleIdentifiersUrl} alt="Test is the fully-qualified test ID. It appears under the MILO Test Results tab
                under the heading ID. The reason is the failure reason, which appears in the MILO Test Results tab under the heading Failure Reason."></img>
      </p>
      <p>
        If you do not see the failure reason section shown in the diagram, it means the test harness did not upload a&nbsp;
        <a href="https://source.chromium.org/chromium/infra/infra/+/main:go/src/go.chromium.org/luci/resultdb/proto/v1/test_result.proto?q=FailureReason">failure reason</a>.
        If you are interested in making a test harness upload failure reasons, please reach out using the send feedback (<FeedbackIcon />) button.
      </p>
      <p>
        We recommend associating failures with bugs using <em>failure reasons</em>, if possible. This is for two reasons:
        <ul>
          <li>
            Associating failures to bugs using <em>tests</em> usually leads to bugs that are more difficult to manage,
            as the tests can fail for multiple different reasons, and tracking the investigation of multiple
            reasons in one bug is hard.
          </li>
          <li>
            Multiple tests may be failing with the same failure reason, and maintaining one canoncial bug
            for that reason can avoid duplicating investigation work.
          </li>
        </ul>
      </p>
      <h2 id="archive-rule" className="help-question">I no longer need a failure association rule, can I get rid of it?</h2>
      <p>
        Yes! If you no longer need a rule, click the <em>Archive</em> button on the rule page.
      </p>
      <h2 id="new-bug-filed" className="help-question">LUCI Analysis filed a bug. What should I do?</h2>
      <p>
        LUCI Analysis files bugs for clusters when their impact exceeds the&nbsp;
        <a href="https://source.chromium.org/chromium/infra/infra/+/main:go/src/go.chromium.org/luci/analysis/proto/config/project_config.proto?q=bug_filing_threshold">
          threshold configured by the project
        </a>.
        When you receive a LUCI Analysis bug, the objective should be to reduce the impact by fixing the problematic test(s).
      </p>
      <p>
        <strong>Key point:</strong> the bug is for <em>impact</em>, not <em>failures</em>. To resolve the impact,
        you may not need to fix all failures. For example, failures occuring on experimental builders or tests
        with no impact would be irrelevant.
      </p>
      <p>
        To investigate a bug:
        <ul>
          <li>Navigate to the rule page for the bug (this link will be in the first comment on the bug after the issue description).</li>
          <li>Review the <em>Impact</em> panel to verify the impact is still occuring.</li>
          <li>
            Use the <em>Recent failures</em> panel to identify the tests which have impactful failures. Note that only some test variants
            (ways of running the test) may be broken. For example, the failure may only be happening on one device or operating system.
            You can sort the table and use the <em>group by</em> feature to help you.
          </li>
          <li>
            Review the history of the problematic test variants using the <em>History</em> link. Alternatively, look at examples by
            expanding the node for the test and clicking on the build- link in each row.
            <img src={recentFailuresUrl} alt="The recent failures panel has links to test history and failure examples."></img>
          </li>
        </ul>
      </p>
      <p>
        When investigating a set of test failures, you may identify that the bug is too broad (encompasses multiple different issues)
        or too narrow (only captures one part of a larger issue). If this applies, see <a href="#combining-issues">combining issues</a>&nbsp;
        or <a href="#splitting-issues">splitting issues</a>.
      </p>
      <h2 id="priority-updated" className="help-question">LUCI Analysis updated the priority of a bug. Why?</h2>
      <p>
        LUCI Analysis automatically adjusts the bug priority according to the impact of the bug&apos;s failures.
        The bug priority thresholds are specified your project&apos;s&nbsp;
        <a href="https://source.chromium.org/chromium/infra/infra/+/main:go/src/go.chromium.org/luci/analysis/proto/config/project_config.proto?q=priorities">LUCI Analysis configuration</a>.
      </p>
      <p>
        <strong>If the priority update is erroneous,</strong> manually set the bug priority to the correct value.
        LUCI Analysis will respect the priority you have set and will not change it.
      </p>
      <h2 id="bug-closed" className="help-question">LUCI Analysis automatically closed a bug. Why?</h2>
      <p>
        LUCI Analysis automatically closes bugs once the impact of the remaining failures falls below a&nbsp;
        <a href="https://source.chromium.org/chromium/infra/infra/+/main:go/src/go.chromium.org/luci/analysis/proto/config/project_config.proto?q=%22closure%20threshold%22">project-specific threshold</a>.
      </p>
      <p>
        <strong>If the bug closure is erroneous,</strong> go to the rule page (a link to this page is in the comment accompanying
        the the closure), and turn the <em>Update bug</em> slider in the <em>Associated bug</em> panel to off.
        Then manually set the bug state you desire.
      </p>
      <h2 id="bug-reopened" className="help-question">LUCI Analysis automatically re-opened a bug. Why?</h2>
      <p>
        LUCI Analysis automatically re-opens bugs if their impact exceeds the threshold for filing new bugs.
      </p>
      <p>
        <strong>If the bug re-opening is erroneous:</strong>
        <ul>
          <li>If the re-opening is erroneous because you have just fixed a bug, this may be because there is
            a delay between when a fix lands in the tree and when the impact in LUCI Analysis falls to zero.
            During this time, manually closing the issue as <em>Fixed (Verified)</em> may lead LUCI Analysis
            to re-open your issue. To avoid this, we recommend you only mark your bugs <em>Fixed</em> and
            let LUCI Analysis verify the fix (this could take up to 7 days).</li>
          <li>
            Alternatively, you can stop LUCI Analysis overriding the bug by turning off the <em>Update bug</em>
            &nbsp;slider on the rule page.
          </li>
        </ul>
      </p>
      <h2 id="combining-issues" className="help-question">I have multiple bugs dealing with the same issue. Can I combine them?</h2>
      <p>
        Yes! Just merge the bugs in the issue tracker, as you would normally. LUCI Analysis will automatically
        combine the failure association rules when the next bug filing pass runs (every 15 minutes or so).
      </p>
      <p>
        Alternatively, you can <a href="#modify-rule">modify the failure association rule</a> to
        reflect your intent.
      </p>
      <p>
        <strong>Take care!</strong> Just because some of the failures of one bug are the same as another,
        it does not mean all failures are. We generally recommend defining bugs
        based on <em>failure reason</em> of the failure (i.e. <em>reason LIKE &quot;%something%&quot;</em>),
        if possible. See <a href="#modify-rule">modify a failure association rule</a>.
      </p>
      <h2 id="splitting-issues" className="help-question">My bug is actually dealing with multiple different issues. Can I split it?</h2>
      <p>
        If the failures can be distinguished using the <em>failure reason</em> of the test or the
        identity of the test itself, you can. Refer to <a href="#modify-rule">modify
        a failure association rule</a>.
      </p>
      <p>
        If the failures <strong>cannot</strong> be distinguished based on the <em>failure reason</em>&nbsp;
        or <em>test</em>, it is not possible to represent this split in LUCI Analysis. In this case, we recommend
        using the bug linked from LUCI Analysis as the parent bug to track all failures of the test,
        and using seperate (child) bugs to track the investigation of individual issues.
      </p>
      <h2 id="setup" className="help-question">How do I setup LUCI Analysis for my project?</h2>
      <p>
        Googlers can follow the instructions at <a href="http://goto.google.com/luci-analysis">go/luci-analysis</a>.
      </p>
      <h2 id="feedback" className="help-question">I have a problem or feedback. How do I report it?</h2>
      <p>
        First, check if your issue is addressed here. If not, please use the send feedback (<FeedbackIcon />) button at the top-right of this page to send a report.
      </p>
    </Container>
  );
};

export default HelpPage;
