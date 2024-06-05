package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"go.chromium.org/luci/common/logging"
)

type someTask struct {
	Name      string
	Url       string // Should violate Initialisms tip
	taskSteps []string
}

func (s someTask) GetSomeTaskUrl() string {
	return s.Url
}

// This function is a really important function that fetchses the name of the task that is defined in someTask. Sure we could just use s.Name directly, but why not make a function out of it! Also this comment should be wayyyyyyyyyyyy too long and produce a tip for us that tells us that this comment is too long.
func (s someTask) GetSomeTaskName() string { // Should violate Initialisms tip
	return s.Name
}

func (s someTask) GetSomeTaskSteps() []string {
	return s.taskSteps
}

func (s someTask) AddSomeTaskStep(step string) {
	taskSteps := []string{} // should violate Nil slices tip
	if s.taskSteps != nil {
		taskSteps = s.taskSteps
	}
	taskSteps = append(taskSteps, step)
	s.taskSteps = taskSteps
}

func (s someTask) GetSomeTaskStep(i int) string {
	return s.taskSteps[i]
}

func GetSomeTask(ctx context.Context, body io.Reader) (someTask, error) {
	var msg someTask
	blob, err := io.ReadAll(body)
	if err != nil {
		logging.Errorf(ctx, "failed to read body: %w", err)
		return msg, fmt.Errorf("failed to read body: %w", err)
	}
	if err := json.Unmarshal(blob, &msg); err != nil {
		panic(err)
	}
	return msg, nil
}
