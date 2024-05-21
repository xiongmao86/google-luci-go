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

// Package legacy handles consuming older versions of the input buffer.
package inputbuffer

import (
	"bytes"
	"encoding/binary"
	"time"

	"go.chromium.org/luci/common/errors"
)

const (
	// The version of the encoding to encode the verdict history.
	EncodingVersion = 2
)

type PositionVerdict struct {
	// The commit position for the verdict.
	CommitPosition int
	// Denotes whether this verdict is a simple expected pass verdict or not.
	// A simple expected pass verdict has only one test result, which is expected pass.
	IsSimpleExpectedPass bool
	// The partition time that this PositionVerdict was ingested.
	// When stored, it is truncated to the nearest hour.
	Hour time.Time
	// The details of the verdict.
	Details VerdictDetails
}

type VerdictDetails struct {
	// Whether a verdict is exonerated or not.
	IsExonerated bool
	// Details of the runs in the verdict.
	Runs []Run
}

type ResultCounts struct {
	// Number of passed result.
	PassCount int
	// Number of failed result.
	FailCount int
	// Number of crashed result.
	CrashCount int
	// Number of aborted result.
	AbortCount int
}

type Run struct {
	// Counts for expected results.
	Expected ResultCounts
	// Counts for unexpected results.
	Unexpected ResultCounts
	// Whether this run is a duplicate run.
	IsDuplicate bool
}

func (r ResultCounts) Count() int {
	return r.PassCount + r.FailCount + r.CrashCount + r.AbortCount
}

// HistorySerializer provides methods to decode and encode History objects.
// Methods on a given instance are only safe to call on one goroutine at
// a time.
type HistorySerializer struct {
	// A preallocated buffer to store encoded, uncompressed verdicts.
	// Avoids needing to allocate a new buffer for every decode/encode
	// operation, with consequent heap requirements and GC churn.
	tempBuf []byte
}

// ensureAndClearBuf returns a temporary buffer with suitable capacity
// and zero length.
func (hs *HistorySerializer) ensureAndClearBuf() {
	if hs.tempBuf == nil {
		// At most the history will have 2000 verdicts (cold buffer).
		// Most verdicts will be simple expected verdict, so 30,000 is probably fine
		// for most cases.
		// In case 30,000 bytes is not enough, Encode() or Decode()
		// will resize to an appropriate size.
		hs.tempBuf = make([]byte, 0, 30000)
	} else {
		hs.tempBuf = hs.tempBuf[:0]
	}
}

// DecodeInto decodes the verdicts in buf, populating the history object.
func (hs *HistorySerializer) DecodeInto(history *History, reader *bytes.Reader) error {
	// Clear existing verdicts to avoid state from a previous
	// decoding leaking.
	verdicts := history.Verdicts[:0]

	var err error
	hs.ensureAndClearBuf()

	// Read verdicts.
	nVerdicts, err := binary.ReadUvarint(reader)
	if err != nil {
		return errors.Annotate(err, "read number of verdicts").Err()
	}
	if nVerdicts > uint64(cap(verdicts)) {
		// The caller has allocated an inappropriately sized buffer.
		return errors.Reason("found %v verdicts to decode, but capacity is only %v", nVerdicts, cap(verdicts)).Err()
	}

	for i := 0; i < int(nVerdicts); i++ {
		// Get the commit position for the verdicts, and if the verdict is simple
		// expected.
		verdict := PositionVerdict{}
		posSim, err := binary.ReadUvarint(reader)
		if err != nil {
			return errors.Annotate(err, "read position simple verdict").Err()
		}
		deltaPos, isSimple := decodePositionSimpleVerdict(posSim)

		verdict.IsSimpleExpectedPass = isSimple
		// First verdict, deltaPos should be the absolute commit position.
		if i == 0 {
			verdict.CommitPosition = deltaPos
		} else {
			// deltaPos records the relative difference.
			verdict.CommitPosition = verdicts[i-1].CommitPosition + deltaPos
		}

		// Get the hour.
		deltaHour, err := binary.ReadVarint(reader)
		if err != nil {
			return errors.Annotate(err, "read delta hour").Err()
		}
		if i == 0 {
			verdict.Hour = time.Unix(deltaHour*3600, 0)
		} else {
			secs := verdicts[i-1].Hour.Unix()
			verdict.Hour = time.Unix(secs+deltaHour*3600, 0)
		}

		// Read the verdict details.
		if !isSimple {
			vd, err := readVerdictDetails(reader)
			if err != nil {
				return errors.Annotate(err, "read verdict details").Err()
			}
			verdict.Details = vd
		}
		verdicts = append(verdicts, verdict)
	}
	history.Verdicts = verdicts

	return err
}

func readVerdictDetails(reader *bytes.Reader) (VerdictDetails, error) {
	vd := VerdictDetails{}
	// Get IsExonerated.
	exoInt, err := binary.ReadUvarint(reader)
	if err != nil {
		return vd, errors.Annotate(err, "read exoneration status").Err()
	}
	vd.IsExonerated = uInt64ToBool(exoInt)

	// Get runs.
	runCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return vd, errors.Annotate(err, "read run count").Err()
	}
	vd.Runs = make([]Run, runCount)
	for i := 0; i < int(runCount); i++ {
		run, err := readRun(reader)
		if err != nil {
			return vd, errors.Annotate(err, "read run").Err()
		}
		vd.Runs[i] = run
	}
	return vd, nil
}

func readRun(reader *bytes.Reader) (Run, error) {
	r := Run{}
	// Read expected passed count.
	expectedPassedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read expected passed count").Err()
	}
	r.Expected.PassCount = int(expectedPassedCount)

	// Read expected failed count.
	expectedFailedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read expected failed count").Err()
	}
	r.Expected.FailCount = int(expectedFailedCount)

	// Read expected crashed count.
	expectedCrashedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read expected crashed count").Err()
	}
	r.Expected.CrashCount = int(expectedCrashedCount)

	// Read expected aborted count.
	expectedAbortedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read expected aborted count").Err()
	}
	r.Expected.AbortCount = int(expectedAbortedCount)

	// Read unexpected passed count.
	unexpectedPassedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read unexpected passed count").Err()
	}
	r.Unexpected.PassCount = int(unexpectedPassedCount)

	// Read unexpected failed count.
	unexpectedFailedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read unexpected failed count").Err()
	}
	r.Unexpected.FailCount = int(unexpectedFailedCount)

	// Read unexpected crashed count.
	unexpectedCrashedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read unexpected crashed count").Err()
	}
	r.Unexpected.CrashCount = int(unexpectedCrashedCount)

	// Read unexpected aborted count.
	unexpectedAbortedCount, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read unexpected aborted count").Err()
	}
	r.Unexpected.AbortCount = int(unexpectedAbortedCount)

	// Read isDuplicate
	isDuplicate, err := binary.ReadUvarint(reader)
	if err != nil {
		return r, errors.Annotate(err, "read is duplicate").Err()
	}
	r.IsDuplicate = uInt64ToBool(isDuplicate)

	return r, nil
}

func appendVerdictDetails(result []byte, vd VerdictDetails) []byte {
	// Encode IsExonerated.
	result = binary.AppendUvarint(result, boolToUInt64(vd.IsExonerated))

	// Encode runs.
	result = binary.AppendUvarint(result, uint64(len(vd.Runs)))
	for _, r := range vd.Runs {
		result = appendRun(result, r)
	}
	return result
}

func appendRun(result []byte, run Run) []byte {
	result = binary.AppendUvarint(result, uint64(run.Expected.PassCount))
	result = binary.AppendUvarint(result, uint64(run.Expected.FailCount))
	result = binary.AppendUvarint(result, uint64(run.Expected.CrashCount))
	result = binary.AppendUvarint(result, uint64(run.Expected.AbortCount))
	result = binary.AppendUvarint(result, uint64(run.Unexpected.PassCount))
	result = binary.AppendUvarint(result, uint64(run.Unexpected.FailCount))
	result = binary.AppendUvarint(result, uint64(run.Unexpected.CrashCount))
	result = binary.AppendUvarint(result, uint64(run.Unexpected.AbortCount))
	result = binary.AppendUvarint(result, boolToUInt64(run.IsDuplicate))
	return result
}

// decodePositionSimpleVerdict decodes the value posSim and returns 2 values.
// 1. The (delta) commit position.
// 2. Whether the verdict is a simple expected passed verdict.
// The last bit of posSim is set to 1 if the verdict is NOT a simple expected pass.
func decodePositionSimpleVerdict(posSim uint64) (int, bool) {
	isSimple := false
	lastBit := posSim & 1
	if lastBit == 0 {
		isSimple = true
	}
	deltaPos := posSim >> 1
	return int(deltaPos), isSimple
}

func boolToUInt64(b bool) uint64 {
	result := 0
	if b {
		result = 1
	}
	return uint64(result)
}

func uInt64ToBool(u uint64) bool {
	return u == 1
}
