// Copyright 2023 The LUCI Authors.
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

package inputbuffer

import (
	"testing"
	"time"

	. "github.com/smartystreets/goconvey/convey"
)

func TestEncodeAndDecode(t *testing.T) {
	Convey(`Encode and decode should return the same result`, t, func() {
		history := History{
			Runs: []Run{
				{
					CommitPosition:       1345,
					IsSimpleExpectedPass: true,
					Hour:                 time.Unix(1000*3600, 0),
				},
				{
					CommitPosition:       1355,
					IsSimpleExpectedPass: false,
					Hour:                 time.Unix(1005*3600, 0),
					Details: RunDetails{
						Expected: ResultCounts{
							PassCount:  1,
							FailCount:  2,
							CrashCount: 3,
							AbortCount: 4,
						},
						Unexpected: ResultCounts{
							PassCount:  5,
							FailCount:  6,
							CrashCount: 7,
							AbortCount: 8,
						},
					},
				},
				{
					CommitPosition:       1355,
					IsSimpleExpectedPass: false,
					Hour:                 time.Unix(1005*3600, 0),
				},
				{
					CommitPosition:       1357,
					IsSimpleExpectedPass: true,
					Hour:                 time.Unix(1003*3600, 0),
				},
				{
					CommitPosition:       1357,
					IsSimpleExpectedPass: false,
					Hour:                 time.Unix(1005*3600, 0),
					Details: RunDetails{
						Expected: ResultCounts{
							PassCount: 1,
						},
						Unexpected: ResultCounts{
							FailCount: 2,
						},
					},
				},
				{
					CommitPosition:       1357,
					IsSimpleExpectedPass: false,
					Hour:                 time.Unix(1005*3600, 0),
					Details: RunDetails{
						Expected: ResultCounts{
							PassCount:  9,
							FailCount:  10,
							CrashCount: 11,
							AbortCount: 12,
						},
						Unexpected: ResultCounts{
							PassCount:  13,
							FailCount:  14,
							CrashCount: 15,
							AbortCount: 16,
						},
					},
				},
			},
		}

		hs := &HistorySerializer{}
		encoded := hs.Encode(history)
		decodedHistory := History{
			Runs: make([]Run, 0, 100),
		}
		err := hs.DecodeInto(&decodedHistory, encoded)
		So(err, ShouldBeNil)
		So(len(decodedHistory.Runs), ShouldEqual, 4)
		So(decodedHistory, ShouldResemble, history)
	})

	Convey(`Encode and decode long history should not have error`, t, func() {
		history := History{}
		history.Runs = make([]Run, 2000)
		for i := 0; i < 2000; i++ {
			history.Runs[i] = Run{
				CommitPosition:       i,
				IsSimpleExpectedPass: false,
				Hour:                 time.Unix(int64(i*3600), 0),
				Details: RunDetails{
					Expected: ResultCounts{
						PassCount: 1,
					},
					Unexpected: ResultCounts{
						FailCount: 2,
					},
				},
			}
		}
		hs := &HistorySerializer{}
		encoded := hs.Encode(history)
		decodedHistory := History{
			Runs: make([]Run, 0, 2000),
		}
		err := hs.DecodeInto(&decodedHistory, encoded)
		So(err, ShouldBeNil)
		So(len(decodedHistory.Runs), ShouldEqual, 2000)
		So(decodedHistory, ShouldResemble, history)
	})
}

func TestInputBuffer(t *testing.T) {
	Convey(`Add item to input buffer`, t, func() {
		ib := NewWithCapacity(10, 100)
		originalHotBuffer := ib.HotBuffer.Runs
		originalColdBuffer := ib.ColdBuffer.Runs

		// Insert 9 verdicts into hot buffer.
		ib.InsertVerdict(createTestVerdict(1, 4))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(2, 2))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(3, 3))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(2, 3))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(4, 5))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(1, 1))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(2, 3))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(7, 8))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		ib.InsertVerdict(createTestVerdict(7, 7))
		So(ib.IsColdBufferDirty, ShouldBeFalse)
		So(len(ib.HotBuffer.Runs), ShouldEqual, 9)
		So(ib.HotBuffer.Runs, ShouldResemble, []Run{
			createTestVerdict(1, 1),
			createTestVerdict(1, 4),
			createTestVerdict(2, 2),
			createTestVerdict(2, 3),
			createTestVerdict(2, 3),
			createTestVerdict(3, 3),
			createTestVerdict(4, 5),
			createTestVerdict(7, 7),
			createTestVerdict(7, 8),
		})
		// Insert the last verdict, expecting a compaction.
		ib.InsertVerdict(createTestVerdict(6, 2))
		So(ib.IsColdBufferDirty, ShouldBeTrue)
		So(len(ib.HotBuffer.Runs), ShouldEqual, 0)
		So(len(ib.ColdBuffer.Runs), ShouldEqual, 10)
		So(ib.ColdBuffer.Runs, ShouldResemble, []Run{
			createTestVerdict(1, 1),
			createTestVerdict(1, 4),
			createTestVerdict(2, 2),
			createTestVerdict(2, 3),
			createTestVerdict(2, 3),
			createTestVerdict(3, 3),
			createTestVerdict(4, 5),
			createTestVerdict(6, 2),
			createTestVerdict(7, 7),
			createTestVerdict(7, 8),
		})

		// The pre-allocated buffer should be retained, at the same capacity.
		So(&ib.HotBuffer.Runs[0:1][0], ShouldEqual, &originalHotBuffer[0:1][0])
		So(&ib.ColdBuffer.Runs[0], ShouldEqual, &originalColdBuffer[0:1][0])
	})

	Convey(`Compaction should maintain order`, t, func() {
		ib := Buffer{
			HotBufferCapacity: 5,
			HotBuffer: History{
				Runs: []Run{
					createTestVerdict(1, 1),
					createTestVerdict(3, 1),
					createTestVerdict(5, 1),
					createTestVerdict(7, 1),
					createTestVerdict(9, 1),
				},
			},
			ColdBufferCapacity: 10,
			ColdBuffer: History{
				// Allocate with capacity 10 so there is enough
				// space to do an in-place compaction.
				Runs: append(make([]Run, 0, 10), []Run{
					createTestVerdict(2, 1),
					createTestVerdict(4, 1),
					createTestVerdict(6, 1),
					createTestVerdict(8, 1),
					createTestVerdict(10, 1),
				}...),
			},
		}
		originalHotBuffer := ib.HotBuffer.Runs
		originalColdBuffer := ib.ColdBuffer.Runs
		So(cap(originalColdBuffer), ShouldEqual, 10)

		ib.Compact()
		So(len(ib.HotBuffer.Runs), ShouldEqual, 0)
		So(len(ib.ColdBuffer.Runs), ShouldEqual, 10)
		So(ib.ColdBuffer.Runs, ShouldResemble, []Run{
			createTestVerdict(1, 1),
			createTestVerdict(2, 1),
			createTestVerdict(3, 1),
			createTestVerdict(4, 1),
			createTestVerdict(5, 1),
			createTestVerdict(6, 1),
			createTestVerdict(7, 1),
			createTestVerdict(8, 1),
			createTestVerdict(9, 1),
			createTestVerdict(10, 1),
		})

		// The pre-allocated buffer should be retained, at the same capacity.
		So(&ib.HotBuffer.Runs[0:1][0], ShouldEqual, &originalHotBuffer[0:1][0])
		So(&ib.ColdBuffer.Runs[0], ShouldEqual, &originalColdBuffer[0:1][0])
	})

	Convey(`Cold buffer should keep old verdicts after compaction`, t, func() {
		ib := Buffer{
			HotBufferCapacity: 2,
			HotBuffer: History{
				Runs: []Run{
					createTestVerdict(7, 1),
					createTestVerdict(9, 1),
				},
			},
			ColdBufferCapacity: 5,
			ColdBuffer: History{
				Runs: []Run{
					createTestVerdict(2, 1),
					createTestVerdict(4, 1),
					createTestVerdict(6, 1),
					createTestVerdict(8, 1),
					createTestVerdict(10, 1),
				},
			},
		}

		ib.Compact()
		So(len(ib.HotBuffer.Runs), ShouldEqual, 0)
		So(len(ib.ColdBuffer.Runs), ShouldEqual, 7)
		So(ib.ColdBuffer.Runs, ShouldResemble, []Run{
			createTestVerdict(2, 1),
			createTestVerdict(4, 1),
			createTestVerdict(6, 1),
			createTestVerdict(7, 1),
			createTestVerdict(8, 1),
			createTestVerdict(9, 1),
			createTestVerdict(10, 1),
		})
	})

	Convey(`EvictBefore`, t, func() {
		buffer := History{
			Runs: []Run{
				createTestVerdict(2, 1),
				createTestVerdict(4, 1),
				createTestVerdict(6, 1),
				createTestVerdict(8, 1),
				createTestVerdict(10, 1),
			},
		}
		originalVerdictsBuffer := buffer.Runs
		So(cap(buffer.Runs), ShouldEqual, 5)

		Convey(`Start of slice`, func() {
			buffer.EvictBefore(0)
			So(buffer, ShouldResemble, History{
				Runs: []Run{
					createTestVerdict(2, 1),
					createTestVerdict(4, 1),
					createTestVerdict(6, 1),
					createTestVerdict(8, 1),
					createTestVerdict(10, 1),
				},
			})

			So(&buffer.Runs[0:1][0], ShouldEqual, &originalVerdictsBuffer[0])
			So(cap(buffer.Runs), ShouldEqual, 5)
		})
		Convey(`Middle of slice`, func() {
			buffer.EvictBefore(2)
			So(buffer, ShouldResemble, History{
				Runs: []Run{
					createTestVerdict(6, 1),
					createTestVerdict(8, 1),
					createTestVerdict(10, 1),
				},
			})

			// The pre-allocated buffer should be retained, at the same capacity.
			So(&buffer.Runs[0:1][0], ShouldEqual, &originalVerdictsBuffer[0])
			So(cap(buffer.Runs), ShouldEqual, 5)
		})
		Convey(`End of slice`, func() {
			buffer.EvictBefore(5)
			So(buffer, ShouldResemble, History{
				Runs: []Run{},
			})

			// The pre-allocated buffer should be retained, at the same capacity.
			So(&buffer.Runs[0:1][0], ShouldEqual, &originalVerdictsBuffer[0])
			So(cap(buffer.Runs), ShouldEqual, 5)
		})
		Convey(`Empty slice`, func() {
			buffer := History{
				Runs: []Run{},
			}
			buffer.EvictBefore(0)
			So(buffer, ShouldResemble, History{
				Runs: []Run{},
			})
		})
	})

	Convey(`Clear`, t, func() {
		ib := NewWithCapacity(5, 10)
		ib.HotBuffer.Runs = append(ib.HotBuffer.Runs, []Run{
			createTestVerdict(1, 1),
			createTestVerdict(3, 1),
			createTestVerdict(5, 1),
			createTestVerdict(7, 1),
			createTestVerdict(9, 1),
		}...)
		ib.ColdBuffer.Runs = append(ib.ColdBuffer.Runs, []Run{
			createTestVerdict(2, 1),
			createTestVerdict(4, 1),
			createTestVerdict(6, 1),
			createTestVerdict(8, 1),
			createTestVerdict(10, 1),
		}...)
		originalHotBuffer := ib.HotBuffer.Runs
		originalColdBuffer := ib.ColdBuffer.Runs

		ib.Clear()

		So(ib, ShouldResemble, &Buffer{
			HotBufferCapacity: 5,
			HotBuffer: History{
				Runs: []Run{},
			},
			ColdBufferCapacity: 10,
			ColdBuffer: History{
				Runs: []Run{},
			},
		})
		// The pre-allocated buffer should be retained, at the same capacity.
		So(&ib.HotBuffer.Runs[0:1][0], ShouldEqual, &originalHotBuffer[0])
		So(&ib.ColdBuffer.Runs[0:1][0], ShouldEqual, &originalColdBuffer[0])
	})
}

func createTestVerdict(pos int, hour int) Run {
	return Run{
		CommitPosition:       pos,
		IsSimpleExpectedPass: true,
		Hour:                 time.Unix(int64(3600*hour), 0),
	}
}
