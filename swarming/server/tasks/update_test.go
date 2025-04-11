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

package tasks

import (
	"bytes"
	"context"
	"testing"
	"time"

	"go.chromium.org/luci/common/clock/testclock"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
	"go.chromium.org/luci/gae/impl/memory"
	"go.chromium.org/luci/gae/service/datastore"
	apipb "go.chromium.org/luci/swarming/proto/api_v2"
	"go.chromium.org/luci/swarming/server/model"
	"go.chromium.org/luci/swarming/server/tqtasks"
)

func TestUpdateOp(t *testing.T) {
	t.Parallel()

	ftt.Run("With mocks", t, func(t *ftt.Test) {
		ctx := memory.Use(context.Background())
		now := time.Date(2044, time.February, 3, 4, 5, 0, 0, time.UTC)
		ctx, _ = testclock.UseTime(ctx, now)
		ctx, tqt := tqtasks.TestingContext(ctx)

		taskID := "65aba3a3e6b99200"
		reqKey, err := model.TaskIDToRequestKey(ctx, taskID)
		assert.NoErr(t, err)

		mgr := NewManager(tqt.Tasks, "swarming-proj", "cur-version", nil, false)

		type entities struct {
			trs *model.TaskResultSummary
			trr *model.TaskRunResult
		}
		createTaskEntities := func(state apipb.TaskState) entities {
			trc := model.TaskResultCommon{
				State: state,
				ResultDBInfo: model.ResultDBInfo{
					Hostname:   "resultdb.example.com",
					Invocation: "invocations/task-65aba3a3e6b99201",
				},
				ServerVersions: []string{"v1"},
				Started:        datastore.NewIndexedNullable(now.Add(-time.Hour)),
			}

			trs := &model.TaskResultSummary{
				Key:              model.TaskResultSummaryKey(ctx, reqKey),
				TaskResultCommon: trc,
				RequestRealm:     "project:realm",
			}
			trs.ServerVersions = addServerVersion(trs.ServerVersions, "v2")

			trr := &model.TaskRunResult{
				Key:              model.TaskRunResultKey(ctx, reqKey),
				TaskResultCommon: trc,
				BotID:            "bot1",
				DeadAfter:        datastore.NewUnindexedOptional(now.Add(time.Hour)),
			}
			assert.NoErr(t, datastore.Put(ctx, trs, trr))
			return entities{
				trs: trs,
				trr: trr,
			}
		}

		t.Run("task_already_complete", func(t *ftt.Test) {
			createTaskEntities(apipb.TaskState_BOT_DIED)
			op := &UpdateOp{
				RequestKey: reqKey,
				BotID:      "bot1",
			}
			outcome, err := mgr.UpdateTxn(ctx, op)
			assert.NoErr(t, err)
			assert.That(t, outcome.MustStop, should.BeTrue)
		})

		t.Run("update_task", func(t *ftt.Test) {
			createTaskEntities(apipb.TaskState_RUNNING)
			op := &UpdateOp{
				RequestKey:       reqKey,
				BotID:            "bot1",
				CostUSD:          10,
				Output:           bytes.Repeat([]byte("a"), 100),
				OutputChunkStart: 0,
			}
			outcome, err := mgr.UpdateTxn(ctx, op)
			assert.NoErr(t, err)
			assert.That(t, outcome.MustStop, should.BeFalse)

			trs := &model.TaskResultSummary{Key: model.TaskResultSummaryKey(ctx, reqKey)}
			assert.NoErr(t, datastore.Get(ctx, trs))
			assert.That(t, trs.CostUSD, should.Equal(op.CostUSD))
			assert.That(t, trs.ServerVersions, should.Match([]string{"cur-version", "v1", "v2"}))
			assert.That(t, trs.StdoutChunks, should.Equal(int64(1)))
			assert.That(t, trs.Modified, should.Match(now))
		})
	})
}

func TestUpdateOutput(t *testing.T) {
	t.Parallel()

	ftt.Run("updateOutput", t, func(t *ftt.Test) {
		ctx := memory.Use(context.Background())

		taskID := "65aba3a3e6b99200"
		reqKey, err := model.TaskIDToRequestKey(ctx, taskID)
		assert.NoErr(t, err)

		createTaskEntities := func(stdoutChunks int64, lastChunkLegth int, lastChunkGaps ...int32) (*model.TaskRunResult, []*model.TaskOutputChunk) {
			trr := &model.TaskRunResult{
				Key: model.TaskRunResultKey(ctx, reqKey),
				TaskResultCommon: model.TaskResultCommon{
					StdoutChunks: stdoutChunks,
				},
			}

			chunks := make([]*model.TaskOutputChunk, stdoutChunks)
			for i := int64(0); i < stdoutChunks; i++ {
				content := bytes.Repeat([]byte("a"), model.ChunkSize)
				if i == stdoutChunks-1 {
					if len(lastChunkGaps) == 0 {
						content = content[:lastChunkLegth]
					} else {
						assert.That(t, len(lastChunkGaps), should.Equal(2))

						gapStart := lastChunkGaps[0]
						gapEnd := lastChunkGaps[1]
						content = bytes.Repeat([]byte("a"), int(gapStart))
						content = append(content, bytes.Repeat([]byte{0}, int(gapEnd-gapStart))...)
						content = append(content, bytes.Repeat([]byte("a"), lastChunkLegth-int(gapEnd))...)
					}
				}
				compressed, err := compress(content)
				assert.NoErr(t, err)
				chunks[i] = &model.TaskOutputChunk{
					Key:   model.TaskOutputChunkKey(ctx, reqKey, i),
					Chunk: compressed,
					Gaps:  lastChunkGaps,
				}
			}
			assert.NoErr(t, datastore.Put(ctx, trr, chunks))
			return trr, chunks
		}

		call := func(trr *model.TaskRunResult, outputChunkStart int64, outputLength int) ([]*model.TaskOutputChunk, int64) {
			op := &UpdateOp{
				RequestKey:       reqKey,
				BotID:            "bot1",
				trr:              trr,
				Output:           bytes.Repeat([]byte("a"), outputLength),
				OutputChunkStart: outputChunkStart,
			}

			chunks, stdoutChunks, err := op.updateOutput(ctx)
			assert.NoErr(t, err)
			return chunks, stdoutChunks
		}

		compare := func(chunk *model.TaskOutputChunk, expected []byte) {
			decompressed, err := decompress(chunk.Chunk)
			assert.NoErr(t, err)
			assert.That(t, decompressed, should.Match(expected))
		}

		t.Run("first_time_update_output_less_than_a_chunk", func(t *ftt.Test) {
			trr, _ := createTaskEntities(0, 0)
			chunks, stdoutChunks := call(trr, 0, 100)
			assert.That(t, stdoutChunks, should.Equal(int64(1)))
			assert.That(t, len(chunks), should.Equal(1))
			compare(chunks[0], bytes.Repeat([]byte("a"), 100))
		})

		t.Run("first_time_update_output_multiple_chunks", func(t *ftt.Test) {
			trr, _ := createTaskEntities(0, 0)
			chunks, stdoutChunks := call(trr, 0, model.ChunkSize+100)
			assert.That(t, stdoutChunks, should.Equal(int64(2)))
			assert.That(t, len(chunks), should.Equal(2))
			compare(chunks[0], bytes.Repeat([]byte("a"), model.ChunkSize))
			compare(chunks[1], bytes.Repeat([]byte("a"), 100))
		})

		t.Run("new_output_from_a_fresh_chunk_no_gap", func(t *ftt.Test) {
			trr, _ := createTaskEntities(1, model.ChunkSize)
			chunks, stdoutChunks := call(trr, model.ChunkSize, model.ChunkSize+100)
			assert.That(t, stdoutChunks, should.Equal(int64(3)))
			assert.That(t, len(chunks), should.Equal(2))
			compare(chunks[0], bytes.Repeat([]byte("a"), model.ChunkSize))
			compare(chunks[1], bytes.Repeat([]byte("a"), 100))

		})

		t.Run("new_output_from_a_fresh_chunk_with_gap", func(t *ftt.Test) {
			trr, _ := createTaskEntities(1, model.ChunkSize)
			chunks, stdoutChunks := call(trr, model.ChunkSize+5, model.ChunkSize+100)
			assert.That(t, stdoutChunks, should.Equal(int64(3)))
			assert.That(t, len(chunks), should.Equal(2))
			expectedChunk := bytes.Repeat([]byte{0}, 5)
			expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), model.ChunkSize-5)...)
			compare(chunks[0], expectedChunk)
			assert.That(t, chunks[0].Gaps, should.Match([]int32{0, 5}))
			compare(chunks[1], bytes.Repeat([]byte("a"), 105))
		})

		t.Run("new_output_append_to_existing_chunk_no_gap", func(t *ftt.Test) {
			trr, _ := createTaskEntities(1, 100)
			chunks, stdoutChunks := call(trr, 100, model.ChunkSize-100)
			assert.That(t, stdoutChunks, should.Equal(int64(1)))
			assert.That(t, len(chunks), should.Equal(1))
			compare(chunks[0], bytes.Repeat([]byte("a"), model.ChunkSize))
		})

		t.Run("new_output_append_to_existing_chunk_with_gap", func(t *ftt.Test) {
			trr, _ := createTaskEntities(2, 100)
			chunks, stdoutChunks := call(trr, model.ChunkSize+110, 500)
			assert.That(t, stdoutChunks, should.Equal(int64(2)))
			assert.That(t, len(chunks), should.Equal(1))
			assert.That(t, chunks[0].Gaps, should.Match([]int32{100, 110}))
			expectedChunk := bytes.Repeat([]byte("a"), 100)
			expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 10)...)
			expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 500)...)
			compare(chunks[0], expectedChunk)
		})

		t.Run("strip_gaps", func(t *ftt.Test) {
			t.Run("chunk_cover_gap", func(t *ftt.Test) {
				//   Gap:       |  |
				//   Chunk:   |      |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 0, 100)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.BeNil)
				compare(chunks[0], bytes.Repeat([]byte("a"), 100))
			})
			t.Run("chunk_fit_gap", func(t *ftt.Test) {
				//   Gap:     |      |
				//   Chunk:   |      |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 20, 10)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.BeNil)
				compare(chunks[0], bytes.Repeat([]byte("a"), 100))
			})
			t.Run("gap_surrounding_chunk", func(t *ftt.Test) {
				//   Gap:     |      |
				//   Chunk:     |  |
				trr, _ := createTaskEntities(1, 100, 20, 40)
				chunks, stdoutChunks := call(trr, 25, 10)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.Match([]int32{20, 25, 35, 40}))
				expectedChunk := bytes.Repeat([]byte("a"), 20)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 5)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 10)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 5)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 60)...)
				compare(chunks[0], expectedChunk)
			})
			t.Run("gap_surrounding_chunk_left_edges_equal", func(t *ftt.Test) {
				//   Gap:     |      |
				//   Chunk:   |  |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 20, 5)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.Match([]int32{25, 30}))
				expectedChunk := bytes.Repeat([]byte("a"), 25)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 5)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 70)...)
				compare(chunks[0], expectedChunk)
			})
			t.Run("gap_surrounding_chunk_right_edges_equal", func(t *ftt.Test) {
				//   Gap:     |      |
				//   Chunk:       |  |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 25, 5)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.Match([]int32{20, 25}))
				expectedChunk := bytes.Repeat([]byte("a"), 20)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 5)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 75)...)
				compare(chunks[0], expectedChunk)
			})
			t.Run("chunk_overlap_gap_left", func(t *ftt.Test) {
				//   Gap:     |   |
				//   Chunk: |   |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 15, 10)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.Match([]int32{25, 30}))
				expectedChunk := bytes.Repeat([]byte("a"), 25)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 5)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 70)...)
				compare(chunks[0], expectedChunk)
			})
			t.Run("chunk_overlap_gap_right", func(t *ftt.Test) {
				//   Gap:     |   |
				//   Chunk:     |   |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 25, 10)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.Match([]int32{20, 25}))
				expectedChunk := bytes.Repeat([]byte("a"), 20)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 5)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 75)...)
				compare(chunks[0], expectedChunk)
			})

			t.Run("no_overlap_chunk_end_touch_gap_start", func(t *ftt.Test) {
				//   Gap:       |   |
				//   Chunk: |   |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 0, 20)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.Match([]int32{20, 30}))
				expectedChunk := bytes.Repeat([]byte("a"), 20)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 10)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 70)...)
				compare(chunks[0], expectedChunk)
			})

			t.Run("no_overlap_chunk_start_touch_gap_end", func(t *ftt.Test) {
				//   Gap:   |   |
				//   Chunk:     |   |
				trr, _ := createTaskEntities(1, 100, 20, 30)
				chunks, stdoutChunks := call(trr, 30, 10)
				assert.That(t, stdoutChunks, should.Equal(int64(1)))
				assert.That(t, len(chunks), should.Equal(1))
				assert.Loosely(t, chunks[0].Gaps, should.Match([]int32{20, 30}))
				expectedChunk := bytes.Repeat([]byte("a"), 20)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte{0}, 10)...)
				expectedChunk = append(expectedChunk, bytes.Repeat([]byte("a"), 70)...)
				compare(chunks[0], expectedChunk)
			})
		})
	})
}
