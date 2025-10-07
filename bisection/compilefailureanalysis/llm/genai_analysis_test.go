
// Copyright 2025 The LUCI Authors.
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
package llm
import (
	"context"
	"testing"
	"github.com/golang/mock/gomock"
	buildbucketpb "go.chromium.org/luci/buildbucket/proto"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/common/logging/gologger"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/bisection/internal/gitiles"
	"go.chromium.org/luci/bisection/model"
	pb "go.chromium.org/luci/bisection/proto/v1"
	"go.chromium.org/luci/bisection/util/testutil"
)
func TestGenAiAnalysis(t *testing.T) {
	t.Parallel()
	// Set up logging to see output in console
	ctx := gologger.StdConfig.Use(context.Background())
	ctx = logging.SetLevel(ctx, logging.Info)
	// Set up UTC test clock
	cl := testclock.New(testclock.TestTimeUTC)
	ctx = clock.Set(ctx, cl)
	// Set up datastore emulator
	ctx = memory.Use(ctx)
	// Set up mocked Gitiles responses
	mockGitilesData := map[string]string{
		"https://chromium.googlesource.com/chromium/src/+log/def456ghi789..abc123def456": `{
  "log": [
    {
      "commit": "abc123def456",
      "tree": "tree123",
      "parents": ["parent123"],
      "author": {
        "name": "Test Author",
        "email": "test@chromium.org",
        "time": "Tue Jan 02 15:04:05 2024"
      },
      "committer": {
        "name": "Commit Bot",
        "email": "commit-bot@chromium.org",
        "time": "Tue Jan 02 15:04:05 2024"
      },
      "message": "Fix undefined function in test.cc\n\nThis change adds the missing function declaration that was causing\nthe compile failure in the test suite.\n\nBug: 123456\nChange-Id: I1234567890abcdef",
      "tree_diff": [
        {
          "type": "modify",
          "old_id": "old123",
          "old_mode": 33188,
          "old_path": "src/test.cc",
          "new_id": "new123",
          "new_mode": 33188,
          "new_path": "src/test.cc"
        }
      ]
    },
    {
      "commit": "commit234def567",
      "tree": "tree234",
      "parents": ["abc123def456"],
      "author": {
        "name": "Another Author",
        "email": "author2@chromium.org",
        "time": "Mon Jan 01 10:00:00 2024"
      },
      "committer": {
        "name": "Commit Bot",
        "email": "commit-bot@chromium.org",
        "time": "Mon Jan 01 10:00:00 2024"
      },
      "message": "Update header includes\n\nChange-Id: I2345678901bcdefg",
      "tree_diff": [
        {
          "type": "modify",
          "old_id": "header_old",
          "old_mode": 33188,
          "old_path": "src/header.h",
          "new_id": "header_new",
          "new_mode": 33188,
          "new_path": "src/header.h"
        }
      ]
    }
  ]
}`,
	}
	ctx = gitiles.MockedGitilesClientContext(ctx, mockGitilesData)
	// Create fake data using testutil
	_, _, cfa := testutil.CreateCompileFailureAnalysisAnalysisChain(ctx, t, 123, "chromium", 456)
	// Create fake regression range
	regressionRange := &pb.RegressionRange{
		FirstFailed: &buildbucketpb.GitilesCommit{
			Host:    "chromium.googlesource.com",
			Project: "chromium/src",
			Ref:     "refs/heads/main",
			Id:      "abc123def456",
		},
		LastPassed: &buildbucketpb.GitilesCommit{
			Host:    "chromium.googlesource.com",
			Project: "chromium/src",
			Ref:     "refs/heads/main",
			Id:      "def456ghi789",
		},
	}
	// Create fake compile logs
	compileLogs := &model.CompileLogs{
		FailureSummaryLog: "error: 'undefined_function' was not declared in this scope\nsrc/test.cc:42:5: error: expected ';' before 'return'",
		StdOutLog:         "error: 'undefined_function' was not declared in this scope\nsrc/test.cc:42:5: error: expected ';' before 'return'",
		NinjaLog: &model.NinjaLog{
			Failures: []*model.NinjaLogFailure{
				{
					Rule:         "cxx",
					Output:       "compilation failed",
					OutputNodes:  []string{"obj/test.o"},
					Dependencies: []string{"src/test.cc", "src/header.h"},
				},
			},
		},
	}
	// Create mock client
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockClient := NewMockClient(ctrl)
	// Mock the GenAI response to return the first commit ID from our test data and a test justification
	mockResponse := "Commit ID: abc123def456\nJustification: This is a test justification."
	mockClient.EXPECT().GenerateContent(gomock.Any(), gomock.Any()).Return(mockResponse, nil)
	// Test the Analyze function with mock client
	result, err := Analyze(ctx, mockClient, cfa, regressionRange, compileLogs)
	assert.Loosely(t, err, should.BeNil)
	assert.Loosely(t, result, should.NotBeNil)
	t.Logf("Analysis completed with status: %v", result.Status)
	// Inspect the datastore to verify suspects were created
	t.Run("inspect_datastore", func(t *testing.T) {
		t.Logf("Found %d suspects in datastore", len(suspects))
		// Verify we have at least one suspect
		assert.Loosely(t, len(suspects), should.BeGreaterThan(0))
		// Verify the suspect has the expected properties
		if len(suspects) > 0 {
			suspect := suspects[0]
			assert.Loosely(t, suspect.Type, should.Equal(model.SuspectType_GenAI))
			assert.Loosely(t, suspect.VerificationStatus, should.Equal(model.SuspectVerificationStatus_Unverified))
			assert.Loosely(t, suspect.Justification, should.Equal("This is a test justification."))
			// Verify commit time is set (should match the time from mock Gitiles data)
			assert.Loosely(t, suspect.CommitTime.IsZero(), should.BeFalse)
			t.Logf("Suspect commit time: %v", suspect.CommitTime)
		}
	})
}
func TestPrepareStackTrace(t *testing.T) {
	t.Parallel()
