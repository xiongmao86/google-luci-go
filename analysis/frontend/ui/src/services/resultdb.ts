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

import { AuthorizedPrpcClient } from '@/clients/authorized_client';

export const getResultDBService = () => {
    const client = new AuthorizedPrpcClient('results.api.cr.dev');
    return new ResultDBService(client);
};

// A service to enumerate metrics.
export class ResultDBService {
    private static SERVICE = 'luci.resultdb.v1.ResultDB';

    client: AuthorizedPrpcClient;

    constructor(client: AuthorizedPrpcClient) {
        this.client = client;
    }

    async getArtifact(request: GetArtifactRequest): Promise<Artifact> {
        return this.client.call(ResultDBService.SERVICE, 'GetArtifact', request);
    }

    async listArtifacts(request: ListArtifactsRequest): Promise<ListArtifactsResponse> {
        return this.client.call(ResultDBService.SERVICE, 'ListArtifacts', request);
    }

    async getTestResult(request: GetTestResultRequest): Promise<TestResult> {
        return this.client.call(ResultDBService.SERVICE, 'GetTestResult', request);
    }

    async queryTestResults(request: QueryTestResultsRequest): Promise<QueryTestResultsResponse> {
        return this.client.call(ResultDBService.SERVICE, 'QueryTestResults', request);
    }

}

export interface GetArtifactRequest {
    // The name of the artifact to get.
    // Format:
    // - For invocation-level artifacts:
    //   "invocations/{INVOCATION_ID}/artifacts/{ARTIFACT_ID}".
    // - For test-result-level artifacts:
    //   "invocations/{INVOCATION_ID}/tests/{URL_ESCAPED_TEST_ID}/results/{RESULT_ID}/artifacts/{ARTIFACT_ID}".
    // where URL_ESCAPED_TEST_ID is the test_id escaped with
    // https://golang.org/pkg/net/url/#PathEscape (see also https://aip.dev/122),
    // and ARTIFACT_ID is documented below.
    // Examples: "screenshot.png", "traces/a.txt".
    name: string;
}

export interface Artifact {
    // Can be used to refer to this artifact.
    // Format:
    // - For invocation-level artifacts:
    //   "invocations/{INVOCATION_ID}/artifacts/{ARTIFACT_ID}".
    // - For test-result-level artifacts:
    //   "invocations/{INVOCATION_ID}/tests/{URL_ESCAPED_TEST_ID}/results/{RESULT_ID}/artifacts/{ARTIFACT_ID}".
    // where URL_ESCAPED_TEST_ID is the test_id escaped with
    // https://golang.org/pkg/net/url/#PathEscape (see also https://aip.dev/122),
    // and ARTIFACT_ID is documented below.
    // Examples: "screenshot.png", "traces/a.txt".
    name: string;

    // A local identifier of the artifact, unique within the parent resource.
    // MAY have slashes, but MUST NOT start with a slash.
    // SHOULD not use backslashes.
    // Regex: ^[[:word:]]([[:print:]]{0,254}[[:word:]])?$
    artifactId: string;

    // A signed short-lived URL to fetch the contents of the artifact.
    // See also fetch_url_expiration.
    fetchUrl: string;

    // When fetch_url expires. If expired, re-request this Artifact.
    fetchUrlExpiration: string;

    // Media type of the artifact.
    // Logs are typically "text/plain" and screenshots are typically "image/png".
    // Optional.
    contentType: string;

    // Size of the file.
    // Can be used in UI to decide between displaying the artifact inline or only
    // showing a link if it is too large.
    sizeBytes: number;

    // Contents of the artifact.
    // This is INPUT_ONLY, and taken by BatchCreateArtifacts().
    // All getter RPCs, such as ListArtifacts(), do not populate values into
    // the field in the response.
    contents: string;

    // The GCS URI of the artifact if it's stored in GCS.
    gcsUri: string;
}

export interface ListArtifactsRequest {
    // Name of the parent, e.g. an invocation (see Invocation.name) or
    // a test result (see TestResult.name).
    parent: string;

    // The maximum number of artifacts to return.
    //
    // The service may return fewer than this value.
    // If unspecified, at most 100 artifacts will be returned.
    // The maximum value is 1000; values above 1000 will be coerced to 1000.
    pageSize?: number;

    // A page token, received from a previous `ListArtifacts` call.
    // Provide this to retrieve the subsequent page.
    //
    // When paginating, all other parameters provided to `ListArtifacts` MUST
    // match the call that provided the page token.
    pageToken?: number;
}

export interface ListArtifactsResponse {
    // The artifacts from the specified parent.
    artifacts: Artifact[];

    // A token, which can be sent as `page_token` to retrieve the next page.
    // If this field is omitted, there were no subsequent pages at the time of
    // request.
    // If the invocation is not finalized, more results may appear later.
    nextPageToken?: string;
}

export interface GetTestResultRequest {
    // The name of the test result to get.
    // RPC.
    // Format:
    // "invocations/{INVOCATION_ID}/tests/{URL_ESCAPED_TEST_ID}/results/{RESULT_ID}".
    // where URL_ESCAPED_TEST_ID is test_id escaped with
    // https://golang.org/pkg/net/url/#PathEscape See also https://aip.dev/122.
    name: string;
}

export interface TestResult {
    // Can be used to refer to this test result, e.g. in ResultDB.GetTestResult
    // RPC.
    // Format:
    // "invocations/{INVOCATION_ID}/tests/{URL_ESCAPED_TEST_ID}/results/{RESULT_ID}".
    // where URL_ESCAPED_TEST_ID is test_id escaped with
    // https://golang.org/pkg/net/url/#PathEscape See also https://aip.dev/122.
    //
    // Output only.
    name: string;

    // Test id, a unique identifier of the test in a LUCI project.
    // Regex: ^[[::print::]]{1,512}$
    //
    // If two tests have a common test id prefix that ends with a
    // non-alphanumeric character, they considered a part of a group. Examples:
    // - "a/b/c"
    // - "a/b/d"
    // - "a/b/e:x"
    // - "a/b/e:y"
    // - "a/f"
    // This defines the following groups:
    // - All items belong to one group because of the common prefix "a/"
    // - Within that group, the first 4 form a sub-group because of the common
    //   prefix "a/b/"
    // - Within that group, "a/b/e:x" and "a/b/e:y" form a sub-group because of
    //   the common prefix "a/b/e:".
    // This can be used in UI.
    // LUCI does not interpret test ids in any other way.
    testId: string;

    // Identifies a test result in a given invocation and test id.
    // Regex: ^[a-z0-9\-_.]{1,32}$
    resultId: string;

    // Description of one specific way of running the test,
    // e.g. a specific bucket, builder and a test suite.
    variant: { def: { [key: string]: string } };

    // Whether the result of test case execution is expected.
    // In a typical Chromium CL, 99%+ of test results are expected.
    // Users are typically interested only in the unexpected results.
    //
    // An unexpected result != test case failure. There are test cases that are
    // expected to fail/skip/crash. The test harness compares the actual status
    // with the expected one(s) and this field is the result of the comparison.
    expected: boolean;

    // Machine-readable status of the test case.
    // MUST NOT be STATUS_UNSPECIFIED.
    status: string;

    // Human-readable explanation of the result, in HTML.
    // MUST be sanitized before rendering in the browser.
    //
    // The size of the summary must be equal to or smaller than 4096 bytes in
    // UTF-8.
    //
    // Supports artifact embedding using custom tags:
    // * <text-artifact> renders contents of an artifact as text.
    //   Usage:
    //   * To embed result level artifact: <text-artifact
    //   artifact-id="<artifact_id>">
    //   * To embed invocation level artifact: <text-artifact
    //   artifact-id="<artifact_id>" inv-level>
    summaryHtml: string;

    // The point in time when the test case started to execute.
    startTime: string;

    // Duration of the test case execution.
    // MUST be equal to or greater than 0.
    duration: number;

    // Metadata for this test result.
    // It might describe this particular execution or the test case.
    // A key can be repeated.
    tags: { key: string, value: string }[];

    // Hash of the variant.
    // hex(sha256(sorted(''.join('%s:%s\n' for k, v in variant.items())))).
    //
    // Output only.
    variantHash: string;

    // Information about the test at the time of its execution.
    testMetadata: TestMetadata;

    // Information about the test failure. Only present if the test failed.
    failureReason: FailureReason;

    // Arbitrary JSON object that contains structured, domain-specific properties
    // of the test result.
    //
    // The serialized size must be <= 4096 bytes.
    properties: string;

    // Whether the test result has been masked so that it includes only metadata.
    // The metadata fields for a TestResult are:
    // * name
    // * test_id
    // * result_id
    // * expected
    // * status
    // * start_time
    // * duration
    // * variant_hash
    // * failure_reason.primary_error_message (truncated to 140 characters)
    //
    // Output only.
    isMasked: boolean;
}

interface FailureReason {
    // The error message that ultimately caused the test to fail. This should
    // only be the error message and should not include any stack traces.
    // An example would be the message from an Exception in a Java test.
    // In the case that a test failed due to multiple expectation failures, any
    // immediately fatal failure should be chosen, or otherwise the first
    // expectation failure.
    // If this field is empty, other fields (including those from the TestResult)
    // may be used to cluster the failure instead.
    //
    // The size of the message must be equal to or smaller than 1024 bytes in
    // UTF-8.
    primaryErrorMessage: string;
}

interface TestMetadata {
    // The original test name.
    name: string;

    // Where the test is defined, e.g. the file name.
    // location.repo MUST be specified.
    location: TestLocation;
}

interface TestLocation {
    // Gitiles URL as the identifier for a repo.
    // Format for Gitiles URL: https://<host>/<project>
    // For example "https://chromium.googlesource.com/chromium/src"
    // Must not end with ".git".
    // SHOULD be specified.
    repo: string;

    // Name of the file where the test is defined.
    // For files in a repository, must start with "//"
    // Example: "//components/payments/core/payment_request_data_util_unittest.cc"
    // Max length: 512.
    // MUST not use backslashes.
    // Required.
    fileName: string;

    // One-based line number where the test is defined.
    line: number
}

export interface QueryTestResultsRequest {
    // Retrieve test results included in these invocations, directly or indirectly
    // (via Invocation.included_invocations).
    //
    // Specifying multiple invocations is equivalent to querying one invocation
    // that includes these.
    invocations: string[];

    // A test result in the response must satisfy this predicate.
    predicate: TestResultPredicate;

    // The maximum number of test results to return.
    //
    // The service may return fewer than this value.
    // If unspecified, at most 100 test results will be returned.
    // The maximum value is 1000; values above 1000 will be coerced to 1000.
    pageSize?: number

    // A page token, received from a previous `QueryTestResults` call.
    // Provide this to retrieve the subsequent page.
    //
    // When paginating, all other parameters provided to `QueryTestResults` MUST
    // match the call that provided the page token.
    pageToken?: string;

    // Fields to include in the response.
    // If not set, the default mask is used where summary_html and tags are
    // excluded.
    // Test result names will always be included even if "name" is not a part of
    // the mask.
    readMask?: string;
}

interface TestResultPredicate {
    // A test result must have a test id matching this regular expression
    // entirely, i.e. the expression is implicitly wrapped with ^ and $.
    testIdRegexp: string;

    // A test result must have a variant satisfying this predicate.
    variant: VariantPredicate;

    // A test result must match this predicate based on TestResult.expected field.
    // Most clients would want to override this field because the default
    // typically causes a large response size.
    expectancy?: Expectancy;

    // If true, filter out exonerated test variants.
    // Mutually exclusive with Expectancy.ALL.
    //
    // If false, the filter is NOT applied.
    // That is, the test result may or may not be exonerated.
    excludeExonerated?: boolean
}

type Expectancy = 'ALL' | 'VARIANTS_WITH_UNEXPECTED_RESULTS' | 'VARIANTS_WITH_ONLY_UNEXPECTED_RESULTS';

interface VariantPredicate {
    // A variant must be equal this definition exactly.
    equals?: Variant;

    // A variant's key-value pairs must contain those in this one.
    contains?: Variant;
}

interface Variant {
    def: { [key: string]: string };
}

export interface QueryTestResultsResponse {
    // Matched test results.
    // Ordered by parent invocation ID, test ID and result ID.
    testResults: TestResult[];

    // A token, which can be sent as `page_token` to retrieve the next page.
    // If this field is omitted, there were no subsequent pages at the time of
    // request.
    nextPageToken?: string;
}