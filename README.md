# luci-go: LUCI services and tools in Go

[![GoDoc](https://godoc.org/go.chromium.org/luci?status.svg)](https://godoc.org/go.chromium.org/luci)


## Installing

LUCI Go code is meant to be worked on from an Chromium
[infra.git](https://chromium.googlesource.com/infra/infra.git) checkout, which
enforces packages versions and Go toolchain version. First get fetch via
[depot_tools.git](https://chromium.googlesource.com/chromium/tools/depot_tools.git)
then run:

    fetch infra
    cd infra/go
    eval `./env.py`
    cd src/go.chromium.org/luci

## Manual Test

Use the prpc command.  You may need to login first with `prpc login`.

You will need 3 GUIDs.
```
export GUID_1=`uuidgen`
export GUID_2=`uuidgen`
export GUID_3=`uuidgen`
```

Each prpc takes input from stdin, the input is shown on the second and subsequent lines of each command.  It is recommended to make files for the input instead.

**Create an invocation**
```
prpc call -format text -verbose staging.results.api.cr.dev luci.resultdb.v1.Recorder.CreateInvocation
invocation_id: "${GUID_1}"
invocation {
  realm: "chromium:public"
  history_options {
    use_invocation_timestamp: true
  }
}
request_id: "${GUID_2}"
```

The response will contain the invocation name.  Put this in the `INV_NAME` env variable.

The verbose output will include a metadata update-token line.  This is required for the CreateTestResult and Finalize steps below, copy the value and place it in the `UPDATE_TOKEN` env variable.

**Add a test result**
```
prpc call -format text -metadata update-token:${UPDATE_TOKEN} staging.results.api.cr.dev luci.resultdb.v1.Recorder.CreateTestResult
invocation: "${INV_NAME}"
test_result {
  test_id: "//fake/1"
  result_id: "fake-001"
  status: FAIL
  expected: false
  summary_html: "<p>This is a fake test result to test failure_reason</p>"
  failure_reason {
    primary_error_message: "Failed because this is not a real test"
  }
}
request_id: "$GUID_3"
```

**Finalize the invocation**
```
prpc call -format text -metadata update-token:${UPDATE_TOKEN} staging.results.api.cr.dev luci.resultdb.v1.Recorder.FinalizeInvocation
name: "${INV_NAME}"
```

**Query the invocation**
```
prpc call -format text staging.results.api.cr.dev luci.resultdb.v1.ResultDB.ListTestResults
invocation: "${INV_NAME}"
read_mask {
  paths: "failure_reason"
}
```

## Contributing

Contributing uses the same flow as [Chromium
contributions](https://www.chromium.org/developers/contributing-code).
