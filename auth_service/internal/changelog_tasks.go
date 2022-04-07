package internal

import (
	"context"
	"errors"
	"fmt"

	"go.chromium.org/luci/auth_service/internal/taskspb"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/server/tq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const TaskClass = "process-change-task"
const TaskQueue = "process-auth-db-change"

func InitializeTasksServer(ctx context.Context) {
	tq.RegisterTaskClass(tq.TaskClass{
		ID:        TaskClass,
		Prototype: (*taskspb.ProcessChangeTask)(nil),
		Kind:      tq.Transactional,
		Queue:     TaskQueue,
		Handler: func(ctx context.Context, payload protoreflect.ProtoMessage) error {
			task := payload.(*taskspb.ProcessChangeTask)
			logging.Infof(ctx, "got revision %d", task.AuthDbRev)
			if task.AuthDbRev < 0 {
				return status.Error(codes.InvalidArgument, "negative revision numbers are not permitted")
			}
			return handleTask(ctx, payload.(*taskspb.ProcessChangeTask))
		},
	})
}

func EnqueueProcessChangeTask(ctx context.Context, authdbrev int64) error {
	if authdbrev < 0 {
		return errors.New("negative revision numbers are not allowed")
	}

	return tq.AddTask(ctx, &tq.Task{
		Payload: &taskspb.ProcessChangeTask{AuthDbRev: authdbrev},
		Title:   fmt.Sprintf("processing authdbrev %d", authdbrev),
		Delay:   0,
	})
}

func handleTask(ctx context.Context, task *taskspb.ProcessChangeTask) error {
	// TODO(cjacomet): Implement
	ensureInitialSnapshot()
	generateChanges()
	return nil
}

func ensureInitialSnapshot() {
	// TODO(cjacomet): Implement
}

func generateChanges() {
	// TODO(cjacomet): Implement
}
