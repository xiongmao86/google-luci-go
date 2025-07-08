# Plan for implementing AIP-160 filtering in the invocation UI

The test investigation invocation page currently has a filter bar.  The only user input supported here is the status of the test results, although test id, variant and variant hash are also supported from the URL.

The requirement is to make test id, variant and variant hash also supported from the filter bar.

I have another CL that adds AIP-160 support to query test variants RPC:

/ A request message for QueryTestVariants RPC.
// Next id: 10.
message QueryTestVariantsRequest {
  // Retrieve test verdicts included in these invocations, directly or indirectly
  // (via Invocation.included_invocations).
  //
  // As of April 2024, a maximum of one invocation may be specified.
  repeated string invocations = 2;

  // A test variant must satisfy this predicate.
  TestVariantPredicate predicate = 6;

  // The maximum number of test results to be included in a test variant.
  //
  // If a test variant has more results than the limit, the remaining results
  // will not be returned.
  // If unspecified, at most 10 results will be included in a test variant.
  // The maximum value is 100; values above 100 will be coerced to 100.
  int32 result_limit = 8;

  // The maximum number of test variants to return.
  //
  // The service may return fewer than this value.
  // If unspecified, at most 100 test variants will be returned.
  // The maximum value is 10,000; values above 10,000 will be coerced to 10,000.
  int32 page_size = 4;

  // A page token, received from a previous `QueryTestVariants` call.
  // Provide this to retrieve the subsequent page.
  //
  // When paginating, all other parameters provided to `QueryTestVariants` MUST
  // match the call that provided the page token.
  string page_token = 5;

  // Fields to include in the response.
  // If not set, the default mask is used where all fields are included.
  //
  // The following fields in results.*.result will NEVER be included even when
  // specified:
  // * test_id
  // * variant_hash
  // * variant
  // * test_metadata
  // Those values can be found in the parent test variant objects.
  //
  // The following fields will ALWAYS be included even when NOT specified:
  // * test_id
  // * variant_hash
  // * status
  google.protobuf.FieldMask read_mask = 7;

  // The ordering of test verdicts in the response.
  //
  // See https://google.aip.dev/132 for syntax.
  //
  // For performance reasons, only two sort orders are supported:
  // - verdict status v1 ascending (order is UNEXPECTED, UNEXPECTEDLY_SKIPPED,
  //   FLAKY, EXONERATED, EXPECTED).
  //   This is the default. It can be explicitly requested by "status" or "status asc".
  // - effective verdict status v2 ascending (by verdict status v2 including any status overrides,
  //   order is FAILED, EXECUTION_ERRORED, PRECLUDED, FLAKY, EXONERATED, SKIPPED & PASSED).
  //   It can be requested by "status_v2_effective" or "status_v2_effective asc"
  //   where status_v2_effective is a virtual field representing the above sort order.
  string order_by = 9;

  // An AIP-160 style filter to select test variants to return.
	//
	// Filtering supports a subset of [AIP-160 filtering](https://google.aip.dev/160).
	//
	// All values are case-sensitive.
	//
	// A bare value is searched for in the column test_id. E.g. ninja.
	//
	// You can use AND, OR and NOT (case sensitive) logical operators, along
	// with grouping. '-' is equivalent to NOT. Multiple bare values are
	// considered to be AND separated.  E.g. These are equivalent:
	// hello world
	// and:
	// hello AND world
	//
	// More examples:
	// a OR b
	// a AND NOT(b or -c)
	//
	// You can filter particular columns with '=', '!=' and ':' (has) operators.
	// The right hand side of the operator must be a simple value. E.g:
	// test_id:telemetry
	// -variant.os:mac
	//
	// Supported columns to search on:
	// - test_id
	// - variant_hash
	// - variant
  string filter = 10;
}

I want to use this to filter testid, variant and variant hash on the server.  Status filtering can remain client side for now.

We already have an AIP-160 filter control used in the analysis clusters page: aip_160_autocomplete.tsx

Please use this component and the new filter field in the RPC to implement filtering in the invocation bar.
