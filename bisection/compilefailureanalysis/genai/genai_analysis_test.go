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

package genai

import (
	"strings"
	"testing"

	"go.chromium.org/luci/bisection/model"
)

func TestPrepareStackTrace(t *testing.T) {
	t.Run("With nil compile logs", func(t *testing.T) {
		result, err := prepareStackTrace(nil)
		if err == nil {
			t.Error("Expected error for nil compile logs")
		}
		if !strings.Contains(err.Error(), "compile logs are nil") {
			t.Errorf("Expected error to contain 'compile logs are nil', got: %s", err.Error())
		}
		if result != "" {
			t.Errorf("Expected empty result, got: %s", result)
		}
	})

	t.Run("With empty compile logs", func(t *testing.T) {
		compileLogs := &model.CompileLogs{}
		result, err := prepareStackTrace(compileLogs)
		if err == nil {
			t.Error("Expected error for empty compile logs")
		}
		if !strings.Contains(err.Error(), "no compile failure information available") {
			t.Errorf("Expected error to contain 'no compile failure information available', got: %s", err.Error())
		}
		if result != "" {
			t.Errorf("Expected empty result, got: %s", result)
		}
	})

	t.Run("With stdout log only", func(t *testing.T) {
		compileLogs := &model.CompileLogs{
			StdOutLog: "Error: compilation failed\nfile.cc:10:5: error: undefined variable",
		}
		result, err := prepareStackTrace(compileLogs)
		if err != nil {
			t.Errorf("Unexpected error: %s", err.Error())
		}
		if !strings.Contains(result, "Stdout Log:") {
			t.Error("Expected result to contain 'Stdout Log:'")
		}
		if !strings.Contains(result, "Error: compilation failed") {
			t.Error("Expected result to contain 'Error: compilation failed'")
		}
		if !strings.Contains(result, "undefined variable") {
			t.Error("Expected result to contain 'undefined variable'")
		}
	})

	t.Run("With ninja log failures", func(t *testing.T) {
		compileLogs := &model.CompileLogs{
			NinjaLog: &model.NinjaLog{
				Failures: []*model.NinjaLogFailure{
					{
						Rule:         "cxx",
						Output:       "compilation error",
						OutputNodes:  []string{"obj/file.o"},
						Dependencies: []string{"file.cc", "header.h"},
					},
				},
			},
		}
		result, err := prepareStackTrace(compileLogs)
		if err != nil {
			t.Errorf("Unexpected error: %s", err.Error())
		}
		if !strings.Contains(result, "Ninja Log Failures:") {
			t.Error("Expected result to contain 'Ninja Log Failures:'")
		}
		if !strings.Contains(result, "Rule: cxx") {
			t.Error("Expected result to contain 'Rule: cxx'")
		}
		if !strings.Contains(result, "compilation error") {
			t.Error("Expected result to contain 'compilation error'")
		}
		if !strings.Contains(result, "obj/file.o") {
			t.Error("Expected result to contain 'obj/file.o'")
		}
	})

	t.Run("With both stdout and ninja logs", func(t *testing.T) {
		compileLogs := &model.CompileLogs{
			StdOutLog: "Build failed",
			NinjaLog: &model.NinjaLog{
				Failures: []*model.NinjaLogFailure{
					{
						Rule:   "link",
						Output: "linking failed",
					},
				},
			},
		}
		result, err := prepareStackTrace(compileLogs)
		if err != nil {
			t.Errorf("Unexpected error: %s", err.Error())
		}
		if !strings.Contains(result, "Stdout Log:") {
			t.Error("Expected result to contain 'Stdout Log:'")
		}
		if !strings.Contains(result, "Build failed") {
			t.Error("Expected result to contain 'Build failed'")
		}
		if !strings.Contains(result, "Ninja Log Failures:") {
			t.Error("Expected result to contain 'Ninja Log Failures:'")
		}
		if !strings.Contains(result, "linking failed") {
			t.Error("Expected result to contain 'linking failed'")
		}
	})
}

func TestPrepareBlamelist(t *testing.T) {
	t.Run("With empty changelogs", func(t *testing.T) {
		result, err := prepareBlamelist([]*model.ChangeLog{})
		if err == nil {
			t.Error("Expected error for empty changelogs")
		}
		if !strings.Contains(err.Error(), "no changelogs available") {
			t.Errorf("Expected error to contain 'no changelogs available', got: %s", err.Error())
		}
		if result != "" {
			t.Errorf("Expected empty result, got: %s", result)
		}
	})

	t.Run("With single changelog", func(t *testing.T) {
		changeLogs := []*model.ChangeLog{
			{
				Commit:  "abc123",
				Message: "Fix compile error\n\nReviewed-on: https://review.example.com/12345",
				Author: model.ChangeLogActor{
					Name:  "John Doe",
					Email: "john@example.com",
					Time:  "Mon Jan 02 15:04:05 2006",
				},
				ChangeLogDiffs: []model.ChangeLogDiff{
					{
						Type:    model.ChangeType_MODIFY,
						NewPath: "file.cc",
					},
				},
			},
		}
		result, err := prepareBlamelist(changeLogs)
		if err != nil {
			t.Errorf("Unexpected error: %s", err.Error())
		}
		if !strings.Contains(result, "CL 1:") {
			t.Error("Expected result to contain 'CL 1:'")
		}
		if !strings.Contains(result, "Commit ID: abc123") {
			t.Error("Expected result to contain 'Commit ID: abc123'")
		}
		if !strings.Contains(result, "John Doe <john@example.com>") {
			t.Error("Expected result to contain 'John Doe <john@example.com>'")
		}
		if !strings.Contains(result, "Message: Fix compile error") {
			t.Error("Expected result to contain 'Message: Fix compile error'")
		}
		if !strings.Contains(result, "MODIFY: file.cc") {
			t.Error("Expected result to contain 'MODIFY: file.cc'")
		}
	})

	t.Run("With multiple changelogs", func(t *testing.T) {
		changeLogs := []*model.ChangeLog{
			{
				Commit:  "def456",
				Message: "Add new feature\n\nSome description",
				Author: model.ChangeLogActor{
					Name:  "Jane Smith",
					Email: "jane@example.com",
					Time:  "Tue Jan 03 16:05:06 2006",
				},
				ChangeLogDiffs: []model.ChangeLogDiff{
					{
						Type:    model.ChangeType_ADD,
						NewPath: "new_file.cc",
					},
				},
			},
			{
				Commit:  "abc123",
				Message: "Fix bug",
				Author: model.ChangeLogActor{
					Name:  "John Doe",
					Email: "john@example.com",
					Time:  "Mon Jan 02 15:04:05 2006",
				},
				ChangeLogDiffs: []model.ChangeLogDiff{
					{
						Type:    model.ChangeType_DELETE,
						OldPath: "old_file.cc",
					},
				},
			},
		}
		result, err := prepareBlamelist(changeLogs)
		if err != nil {
			t.Errorf("Unexpected error: %s", err.Error())
		}
		if !strings.Contains(result, "CL 1:") {
			t.Error("Expected result to contain 'CL 1:'")
		}
		if !strings.Contains(result, "def456") {
			t.Error("Expected result to contain 'def456'")
		}
		if !strings.Contains(result, "Jane Smith") {
			t.Error("Expected result to contain 'Jane Smith'")
		}
		if !strings.Contains(result, "ADD: new_file.cc") {
			t.Error("Expected result to contain 'ADD: new_file.cc'")
		}
		if !strings.Contains(result, "CL 2:") {
			t.Error("Expected result to contain 'CL 2:'")
		}
		if !strings.Contains(result, "abc123") {
			t.Error("Expected result to contain 'abc123'")
		}
		if !strings.Contains(result, "DELETE: old_file.cc") {
			t.Error("Expected result to contain 'DELETE: old_file.cc'")
		}
	})
}

