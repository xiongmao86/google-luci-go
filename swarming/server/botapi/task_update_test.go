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

package botapi

import (
	"context"
	"encoding/base64"
	"testing"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"go.chromium.org/luci/server/auth/authtest"
	"go.chromium.org/luci/server/secrets"

	internalspb "go.chromium.org/luci/swarming/proto/internals"
	"go.chromium.org/luci/swarming/server/botsrv"
	"go.chromium.org/luci/swarming/server/hmactoken"
	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/tasks"
)

func TestTaskUpdate(t *testing.T) {
	t.Parallel()

	ftt.Run("Validation", t, func(t *ftt.Test) {
		testCases := []struct {
			name        string
			req         *TaskUpdateRequest
			taskIDInBot string
			err         string
		}{
			{
				name: "no_task_id",
				req:  &TaskUpdateRequest{},
				err:  "task ID is required",
			},
			{
				name: "wrong_task_id",
				req: &TaskUpdateRequest{
					TaskID: "65aba3a3e6b99101",
				},
				err: `wrong task ID "65aba3a3e6b99101": the bot is not executing this task`,
			},
			{
				name: "invalid_task_id",
				req: &TaskUpdateRequest{
					TaskID: "invalid",
				},
				taskIDInBot: "invalid",
				err:         `invalid task ID "invalid"`,
			},
		}

		srv := BotAPIServer{}
		for _, tc := range testCases {
			t.Run(tc.name, func(t *ftt.Test) {
				taskIDInBot := tc.taskIDInBot
				if taskIDInBot == "" {
					taskIDInBot = "65aba3a3e6b99201"
				}
				r := &botsrv.Request{
					CurrentTaskID: taskIDInBot,
				}
				_, err := srv.TaskUpdate(context.Background(), tc.req, r)
				assert.That(t, err, should.ErrLike(tc.err))
			})
		}
	})

	ftt.Run("with_mock", t, func(t *ftt.Test) {
		ctx := memory.Use(context.Background())
		ctx, _ = testclock.UseTime(ctx, testclock.TestRecentTimeUTC)

		secret := hmactoken.NewStaticSecret(secrets.Secret{
			Active: []byte("secret"),
		})

		call := func(botEventType model.BotEventType, mustStop bool) *TaskUpdateResponse {
			ctx := auth.WithState(ctx, &authtest.FakeState{
				Identity: "bot:some-bot",
			})

			srv := BotAPIServer{
				hmacSecret: secret,
				submitUpdate: func(ctx context.Context, u *model.BotInfoUpdate) error {
					return datastore.RunInTransaction(ctx, func(ctx context.Context) error {
						proceed, err := u.Prepare(ctx, nil)
						assert.NoErr(t, err)
						assert.That(t, proceed, should.BeTrue)
						u.EventType = u.CalculateEventType(ctx)
						assert.That(t, u.EventType, should.Equal(botEventType))
						return nil
					}, nil)
				},
				taskWriteOp: &tasks.TaskWriteOpForTests{
					MockedUpdateTxn: func(ctx context.Context, op *tasks.UpdateOp) (*tasks.UpdateTxnOutcome, error) {
						return &tasks.UpdateTxnOutcome{BotEventType: botEventType, MustStop: mustStop}, nil
					},
				},
			}

			r := &botsrv.Request{
				CurrentTaskID: "65aba3a3e6b99201",
				Session: &internalspb.Session{
					BotId:     "some-bot",
					SessionId: "session-id",
				},
			}
			resp, err := srv.TaskUpdate(ctx, &TaskUpdateRequest{TaskID: "65aba3a3e6b99201"}, r)
			assert.NoErr(t, err)
			return resp.(*TaskUpdateResponse)
		}

		t.Run("BotEventTaskCompleted", func(t *ftt.Test) {
			resp := call(model.BotEventTaskCompleted, true)
			assert.That(t, resp.MustStop, should.BeTrue)
			assert.That(t, resp.OK, should.BeTrue)
		})

		t.Run("BotEventTaskKilled", func(t *ftt.Test) {
			resp := call(model.BotEventTaskKilled, true)
			assert.That(t, resp.MustStop, should.BeTrue)
			assert.That(t, resp.OK, should.BeTrue)
		})

		t.Run("BotEventTaskUpdate", func(t *ftt.Test) {
			resp := call(model.BotEventTaskUpdate, false)
			assert.That(t, resp.MustStop, should.BeFalse)
			assert.That(t, resp.OK, should.BeTrue)
		})
	})
}

func TestDecodeOutput(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		input    string
		expected []byte
	}{
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
		{
			name:     "valid base64",
			input:    base64.StdEncoding.EncodeToString([]byte("hello world")),
			expected: []byte("hello world"),
		},
		{
			name:     "invalid base64",
			input:    "invalid base64",
			expected: []byte("invalid base64"),
		},
		{
			name:     "corrupt base64",
			input:    "SGVsbG8gV29ybGQ====", // Extra = at the end
			expected: []byte("SGVsbG8gV29ybGQ===="),
		},
		{
			name:     "corrupt base64 with non-ascii",
			input:    "SGVsbG8gV29ybGQ=😊", // Extra = at the end and non-ascii
			expected: []byte("SGVsbG8gV29ybGQ=?"),
		},
		{
			name:     "non-ascii",
			input:    "hello 😊 world",
			expected: []byte("hello ? world"),
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			actual := decodeOutput(context.Background(), tc.input)
			assert.That(t, actual, should.Match(tc.expected))
		})
	}
}
