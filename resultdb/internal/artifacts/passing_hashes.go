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

package artifacts

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"regexp"
	"sync"
	"unicode/utf8"

	"google.golang.org/genproto/googleapis/bytestream"
	"google.golang.org/grpc/codes"

	farm "github.com/leemcloughlin/gofarmhash"
	"go.chromium.org/luci/grpc/appstatus"

	pb "go.chromium.org/luci/resultdb/proto/v1"
)

const (
	maxLineLengthBytes = 100 * 1024      // 100 KiB
	maxContentBytes    = 9 * 1024 * 1024 // 9 MiB
)

var (
	errBinaryFileDetected = appstatus.Errorf(codes.InvalidArgument, "artifact appears to be a binary file (contains lines over %d KB or invalid UTF-8 sequences)", maxLineLengthBytes/1024)
	normalizePattern      = `(?:(?:(Sat|Sun|Mon|Tue|Wed|Thu|Fri|Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec|UTC|PDT|PST)[,\s]+))|(?:(?:([A-fa-f0-9]{1,4}::?){1,7}[A-fa-f0-9]{1,4}))|(?:(?:([A-fa-f0-9]{2}[:-]){5}[A-fa-f0-9]{2}))|(?:(?:https?\:\S*))|(?:(?:\/[user|usr|tmp|dev|home|run|devices|lib|root]+\/\S*))|(?:(?:chromeos\d+-row\d+-\S*|chrome-bot@S*))|(?:(?:SSID=\S*))|(?:(?:hexdump\(len=.*))|(?:(?:\w{32,}))|(?:(?:0x[A-fa-f0-9]+|[A-fa-f0-9x]{8,}|[A-fa-f0-9]{4,}[\-\_\'\]+|\:[A-fa-f0-9]{4,}))|(?:(?:(-)?[0-9]+))`
	normalizeRegex        = regexp.MustCompile(normalizePattern)
)

// pageToken must be defined here as well for encoding/decoding.
type pageToken struct {
	NextByteOffset int64 `json:"b"`
	NextLineNumber int32 `json:"l"`
}

// ProcessPassingStream reads a passing artifact's stream to populate a set of line hashes.
func ProcessPassingStream(stream bytestream.ByteStream_ReadClient, passingHashes map[int64]struct{}, mutex *sync.Mutex) error {
	var buffer []byte
	for {
		// Read from stream if our buffer doesn't contain a full line.
		if bytes.IndexByte(buffer, '\n') == -1 {
			resp, err := stream.Recv()
			if err != nil {
				if err == io.EOF {
					break // Finished reading from stream.
				}
				return err // A real error.
			}
			buffer = append(buffer, resp.Data...)
		}

		// Process all complete lines currently in the buffer.
		for {
			newlineIdx := bytes.IndexByte(buffer, '\n')
			if newlineIdx == -1 {
				// No more complete lines, need to read more from stream.
				if len(buffer) > maxLineLengthBytes {
					return errBinaryFileDetected
				}
				break
			}
			if newlineIdx > maxLineLengthBytes {
				return errBinaryFileDetected
			}

			line := buffer[:newlineIdx]
			h, hashErr := hashLine(line)
			if hashErr != nil {
				return hashErr
			}
			mutex.Lock()
			passingHashes[h] = struct{}{}
			mutex.Unlock()

			// Consume the line (including newline) from the buffer.
			buffer = buffer[newlineIdx+1:]
		}
	}

	// After the loop, what's left in buffer is the final line (no trailing newline).
	if len(buffer) > 0 {
		h, hashErr := hashLine(buffer)
		if hashErr != nil {
			return hashErr
		}
		mutex.Lock()
		passingHashes[h] = struct{}{}
		mutex.Unlock()
	}
	return nil
}

// ProcessFailingStream reads the failing artifact's stream and compares it to the passing hashes.
func ProcessFailingStream(stream bytestream.ByteStream_ReadClient, passingHashes map[int64]struct{}, view pb.CompareArtifactLinesRequest_View, pageSize int32, startByte int64, startLine int32) (*pb.CompareArtifactLinesResponse, error) {
	var buffer []byte
	var ranges []*pb.CompareArtifactLinesResponse_FailureOnlyRange
	var currentRangeContent bytes.Buffer
	var nextPageToken string
	var totalContentBytesInResponse int64

	currentLine := startLine
	currentByte := startByte
	rangeStartLine := int32(-1)
	rangeStartByte := int64(-1)
	pageFull := false

processLoop:
	for {
		// Read from stream if buffer might not contain a full line.
		if bytes.IndexByte(buffer, '\n') == -1 {
			resp, err := stream.Recv()
			if err != nil {
				if err == io.EOF {
					break processLoop // Finished reading stream.
				}
				return nil, err // A real error.
			}
			buffer = append(buffer, resp.Data...)
		}

		// Process all complete lines currently in the buffer.
		for {
			newlineIdx := bytes.IndexByte(buffer, '\n')
			if newlineIdx == -1 {
				// No more complete lines, need to read more from stream.
				if len(buffer) > maxLineLengthBytes {
					return nil, errBinaryFileDetected
				}
				break
			}
			if newlineIdx > maxLineLengthBytes {
				return nil, errBinaryFileDetected
			}

			line := buffer[:newlineIdx]
			h, hashErr := hashLine(line)
			if hashErr != nil {
				return nil, hashErr
			}
			_, present := passingHashes[h]

			if !present { // This is a failure-only line.
				if rangeStartLine == -1 {
					rangeStartLine = currentLine
					rangeStartByte = currentByte
				}
				if view == pb.CompareArtifactLinesRequest_RANGES_WITH_CONTENT {
					if totalContentBytesInResponse+int64(len(line))+1 > maxContentBytes {
						pageFull = true
						break processLoop
					}
					if currentRangeContent.Len() > 0 {
						currentRangeContent.WriteByte('\n')
						totalContentBytesInResponse += 1
					}
					currentRangeContent.Write(line)
					totalContentBytesInResponse += int64(len(line))
				}
			} else { // This is a passing line.
				if rangeStartLine != -1 { // Close the open range.
					r := &pb.CompareArtifactLinesResponse_FailureOnlyRange{
						StartLine: rangeStartLine, EndLine: currentLine,
						StartByte: rangeStartByte, EndByte: currentByte,
					}
					if view == pb.CompareArtifactLinesRequest_RANGES_WITH_CONTENT {
						r.Lines = linesFromBytes(currentRangeContent.Bytes())
					}
					ranges = append(ranges, r)
					rangeStartLine, rangeStartByte = -1, -1
					currentRangeContent.Reset()

					if int32(len(ranges)) >= pageSize {
						pageFull = true
						break processLoop
					}
				}
			}

			// Consume line from buffer and advance counters.
			buffer = buffer[newlineIdx+1:]
			currentLine++
			currentByte += int64(len(line)) + 1
		}
	}

	// After loop, what's left in buffer is the final line (no trailing newline).
	if !pageFull && len(buffer) > 0 {
		line := buffer
		h, hashErr := hashLine(line)
		if hashErr != nil {
			return nil, hashErr
		}
		_, present := passingHashes[h]
		if !present {
			if rangeStartLine == -1 {
				rangeStartLine = currentLine
				rangeStartByte = currentByte
			}
			if view == pb.CompareArtifactLinesRequest_RANGES_WITH_CONTENT {
				if currentRangeContent.Len() > 0 {
					currentRangeContent.WriteByte('\n')
				}
				currentRangeContent.Write(line)
			}
		}
		// This was the last line.
		currentLine++
		currentByte += int64(len(line))
	}

	// If a range was still open when we finished, close it.
	if rangeStartLine != -1 && !pageFull {
		r := &pb.CompareArtifactLinesResponse_FailureOnlyRange{
			StartLine: rangeStartLine, EndLine: currentLine,
			StartByte: rangeStartByte, EndByte: currentByte,
		}
		if view == pb.CompareArtifactLinesRequest_RANGES_WITH_CONTENT {
			r.Lines = linesFromBytes(currentRangeContent.Bytes())
		}
		ranges = append(ranges, r)
	}

	// Generate page token if we broke out of the loop because the page was full.
	if pageFull {
		var err error
		nextPageToken, err = encodePageToken(&pageToken{NextByteOffset: currentByte, NextLineNumber: currentLine})
		if err != nil {
			return nil, appstatus.Errorf(codes.Internal, "failed to encode next page token: %v", err)
		}
	}

	return &pb.CompareArtifactLinesResponse{FailureOnlyRanges: ranges, NextPageToken: nextPageToken}, nil
}

func hashLine(line []byte) (int64, error) {
	if !utf8.Valid(line) {
		return 0, errBinaryFileDetected
	}
	normalized := normalizeRegex.ReplaceAllString(string(line), "")
	return int64(farm.FingerPrint64([]byte(normalized))), nil
}

func linesFromBytes(b []byte) []string {
	byteLines := bytes.Split(b, []byte("\n"))
	lines := make([]string, len(byteLines))
	for i, l := range byteLines {
		lines[i] = string(l)
	}
	return lines
}

func encodePageToken(pt *pageToken) (string, error) {
	b, err := json.Marshal(pt)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}
