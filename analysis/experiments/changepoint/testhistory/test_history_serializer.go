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

package testhistory

import (
	"encoding/binary"
	"io"

	"go.chromium.org/luci/common/errors"
)

func writeTestHistories(w io.Writer, histories []TestHistory) error {
	if err := binary.Write(w, binary.BigEndian, int32(len(histories))); err != nil {
		return err
	}
	for i, history := range histories {
		if err := writeTestHistory(w, history); err != nil {
			return errors.Annotate(err, "test history %v", i).Err()
		}
	}
	return nil
}

func writeTestHistory(w io.Writer, history TestHistory) error {
	if err := writeString(w, history.TestID); err != nil {
		return err
	}
	if err := writeString(w, history.VariantHash); err != nil {
		return err
	}
	if err := writeString(w, history.Host); err != nil {
		return err
	}
	if err := writeString(w, history.Project); err != nil {
		return err
	}
	if err := writeString(w, history.Ref); err != nil {
		return err
	}

	if err := binary.Write(w, binary.BigEndian, int32(len(history.CommitPositions))); err != nil {
		return err
	}
	for i, cp := range history.CommitPositions {
		if err := writeCommitPosition(w, cp); err != nil {
			return errors.Annotate(err, "commit position %v", i).Err()
		}
	}
	return nil
}

func writeCommitPosition(w io.Writer, value CommitPosition) error {
	var buf [4 + (2 * 3)]byte
	binary.BigEndian.PutUint32(buf[0:4], uint32(value.Position))
	binary.BigEndian.PutUint16(buf[4:6], uint16(value.HasUnexpectedCount))
	binary.BigEndian.PutUint16(buf[6:8], uint16(value.TotalCount))
	binary.BigEndian.PutUint16(buf[8:10], uint16(len(value.Verdicts)))
	_, err := w.Write(buf[:])
	if err != nil {
		return err
	}
	for i, verdict := range value.Verdicts {
		if err := writeVerdict(w, verdict); err != nil {
			return errors.Annotate(err, "verdict %v", i).Err()
		}
	}
	return nil
}

func writeVerdict(w io.Writer, value Verdict) error {
	var buf [2 + 2 + 1 + 2]byte
	binary.BigEndian.PutUint16(buf[0:2], uint16(value.UnexpectedResultCount))
	binary.BigEndian.PutUint16(buf[2:4], uint16(value.ResultCount))
	if value.HasGerritChanges {
		buf[4] = 1
	}
	binary.BigEndian.PutUint16(buf[5:7], uint16(len(value.FailureReasons)))
	_, err := w.Write(buf[:])
	if err != nil {
		return err
	}

	for i, reason := range value.FailureReasons {
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(reason))
		_, err := w.Write(buf[:])
		if err != nil {
			return errors.Annotate(err, "failure reason %v", i).Err()
		}
	}
	return nil
}

func writeString(w io.Writer, value string) error {
	if err := binary.Write(w, binary.BigEndian, int32(len(value))); err != nil {
		return err
	}
	if _, err := w.Write([]byte(value)); err != nil {
		return err
	}
	return nil
}

func readTestHistories(r io.Reader) ([]TestHistory, error) {
	var count int32
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return nil, err
	}
	results := make([]TestHistory, 0, int(count))
	for i := 0; i < int(count); i++ {
		history, err := readTestHistory(r)
		if err != nil {
			return nil, errors.Annotate(err, "test history %v", i).Err()
		}
		results = append(results, history)
	}
	return results, nil
}

func readTestHistory(r io.Reader) (TestHistory, error) {
	var result TestHistory
	var err error
	result.TestID, err = readString(r)
	if err != nil {
		return TestHistory{}, err
	}
	result.VariantHash, err = readString(r)
	if err != nil {
		return TestHistory{}, err
	}
	result.Host, err = readString(r)
	if err != nil {
		return TestHistory{}, err
	}
	result.Project, err = readString(r)
	if err != nil {
		return TestHistory{}, err
	}
	result.Ref, err = readString(r)
	if err != nil {
		return TestHistory{}, err
	}

	var commitPositionCount int32
	if err := binary.Read(r, binary.BigEndian, &commitPositionCount); err != nil {
		return TestHistory{}, err
	}
	commitPositions := make([]CommitPosition, 0, int(commitPositionCount))
	for i := 0; i < int(commitPositionCount); i++ {
		cp, err := readCommitPosition(r)
		if err != nil {
			return TestHistory{}, errors.Annotate(err, "commit position %v", i).Err()
		}
		commitPositions = append(commitPositions, cp)
	}
	result.CommitPositions = commitPositions
	return result, nil
}

func readCommitPosition(r io.Reader) (CommitPosition, error) {
	var buf [4 + (2 * 3)]byte
	_, err := io.ReadFull(r, buf[:])
	if err != nil {
		return CommitPosition{}, err
	}

	var result CommitPosition
	result.Position = int(binary.BigEndian.Uint32(buf[0:4]))
	result.HasUnexpectedCount = int(binary.BigEndian.Uint16(buf[4:6]))
	result.TotalCount = int(binary.BigEndian.Uint16(buf[6:8]))
	verdictCount := int(binary.BigEndian.Uint16(buf[8:10]))

	verdicts := make([]Verdict, 0, verdictCount)
	for i := 0; i < verdictCount; i++ {
		verdict, err := readVerdict(r)
		if err != nil {
			return CommitPosition{}, nil
		}
		verdicts = append(verdicts, verdict)
	}
	result.Verdicts = verdicts
	return result, nil
}

func readVerdict(r io.Reader) (Verdict, error) {
	var buf [2 + 2 + 1 + 2]byte
	_, err := io.ReadFull(r, buf[:])
	if err != nil {
		return Verdict{}, err
	}
	var result Verdict
	result.UnexpectedResultCount = int(binary.BigEndian.Uint16(buf[0:2]))
	result.ResultCount = int(binary.BigEndian.Uint16(buf[2:4]))
	result.HasGerritChanges = buf[4]&1 != 0

	reasonCount := int(binary.BigEndian.Uint16(buf[5:7]))
	reasons := make([]int64, 0, reasonCount)
	for i := 0; i < reasonCount; i++ {
		var buf [8]byte
		_, err := io.ReadFull(r, buf[:])
		if err != nil {
			return Verdict{}, err
		}
		reason := int64(binary.BigEndian.Uint64(buf[:]))
		reasons = append(reasons, reason)
	}
	result.FailureReasons = reasons
	return result, nil
}

func readString(r io.Reader) (string, error) {
	var length int32
	if err := binary.Read(r, binary.BigEndian, &length); err != nil {
		return "", err
	}
	buffer := make([]byte, length)
	position := 0
	for position < int(length) {
		n, err := r.Read(buffer[position:])
		if err != nil {
			return "", err
		}
		position += n
	}
	return string(buffer), nil
}
