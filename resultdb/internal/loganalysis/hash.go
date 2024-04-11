// Copyright 2024 The LUCI Authors.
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

package loganalysis

import (
	"fmt"
	"hash/fnv"
	"io"
	"regexp"
)

// NormalizeByReplace removes the environment specific patterns from the line, e.g. IDs.
func NormalizeByReplace(line string) string {
	normalized := line
	for _, re := range NormalizationRegexps {
		if re.Compiled == nil {
			fmt.Printf("Compiled is null")
		}
		normalized = re.Compiled.ReplaceAllString(normalized, re.Description)
	}
	return normalized
}

// NormalizeByReplace removes the environment specific patterns from the line, e.g. IDs.
func NormalizeByReplaceBytes(line []byte) []byte {
	normalized := line
	for _, re := range NormalizationRegexps {
		if re.Compiled == nil {
			fmt.Printf("Compiled is null")
		}
		normalized = re.Compiled.ReplaceAll(normalized, []byte(re.Description))
	}
	return normalized
}

// NormalizeByReplace removes the environment specific patterns from the line, e.g. IDs.
func NormalizeByReplaceCombined(line string) string {
	return CombinedRegexp.ReplaceAllString(line, "")
}

// NormalizeByReplace removes the environment specific patterns from the line, e.g. IDs.
func NormalizeByReplaceCombinedBytes(line []byte) []byte {
	return CombinedRegexp.ReplaceAll(line, []byte{})
}

// hash provides a 64-bit hash of the line string.
func hash(line string) uint64 {
	f := fnv.New64()
	f.Write([]byte(line))
	return f.Sum64()
}

// hash provides a 64-bit hash of the line string.
func hashBytes(line []byte) uint64 {
	f := fnv.New64()
	f.Write(line)
	return f.Sum64()
}

func NormalizeAndHash(line []byte) uint64 {
	f := fnv.New64()
	left := line[:]
	for len(left) > 0 {
		m := CombinedRegexp.FindIndex(left)
		if m == nil {
			f.Write(line)
			break
		}
		f.Write(left[0:m[0]])
		left = left[m[1]:]
	}
	return f.Sum64()
}

var NumbersOnlyRegExp = regexp.MustCompile(`[0-9]+`)

func NormalizeAndHashNumbersOnly(line []byte) uint64 {
	f := fnv.New64()
	left := line[:]
	for len(left) > 0 {
		m := NumbersOnlyRegExp.FindIndex(left)
		if m == nil {
			f.Write(line)
			break
		}
		f.Write(left[0:m[0]])
		left = left[m[1]:]
	}
	return f.Sum64()
}

func NormalizeAndHashNumbersOnlyCustomParser(line []byte) uint64 {
	f := fnv.New64()
	for _, b := range line {
		if b < '0' || b > '9' {
			f.Write([]byte{b})
		}
	}
	return f.Sum64()
}

type Rule struct {
	Prefix             []byte
	PeekNextCharSet    []byte
	ContinueUntilSpace bool
	ContinueHex        bool
	ContinueAll        bool
}

var rules = map[byte][]Rule{
	'c': {
		{Prefix: []byte("chromeos"), PeekNextCharSet: []byte("0123456789"), ContinueUntilSpace: true},
	},
	'h': {
		{Prefix: []byte("http:"), ContinueUntilSpace: true},
		{Prefix: []byte("https:"), ContinueUntilSpace: true},
		{Prefix: []byte("hexdump(len="), ContinueAll: true},
	},
	'S': {
		{Prefix: []byte("SSID="), ContinueUntilSpace: true},
	},
	'0': {
		{Prefix: []byte("0x"), ContinueHex: true},
	},
}

func init() {
	timestamp_letters := []string{
		"Sat", "Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec", "UTC", "PDT", "PST",
	}
	for _, v := range timestamp_letters {
		b := []byte(v)
		part := rules[b[0]]
		part = append(part, Rule{Prefix: b, PeekNextCharSet: []byte(", ")})
		rules[b[0]] = part
	}
	local_dirs := []string{
		"/user/", "/usr/", "/tmp/", "/dev/", "/home/", "/run/", "/devices/", "/lib/", "/root/",
	}
	for _, v := range local_dirs {
		b := []byte(v)
		part := rules[b[0]]
		part = append(part, Rule{Prefix: b, ContinueUntilSpace: true})
		rules[b[0]] = part
	}
}

func NormalizeAndHashCustomParser(w io.Writer, line []byte) uint64 {
	f := fnv.New64()
	hexCheckedTo := -1
	keyCheckedTo := -1
OUTER:
	for i := 0; i < len(line); i++ {
		b := line[i]
		if applicable, ok := rules[b]; ok {
		APPLICABLE:
			for _, a := range applicable {
				// Check prefix.
				if i+len(a.Prefix) > len(line) {
					continue APPLICABLE
				}
				for j := 1; j < len(a.Prefix); j++ {
					if a.Prefix[j] != line[i+j] {
						continue APPLICABLE
					}
				}
				// Check PeekNextCharSet if present.
				if a.PeekNextCharSet != nil {
					if i+len(a.Prefix) == len(line) {
						continue APPLICABLE
					}
					found := false
					for _, n := range a.PeekNextCharSet {
						if line[i+len(a.Prefix)] == n {
							found = true
							break
						}
					}
					if !found {
						continue APPLICABLE
					}
				}
				// The rule matched, now extend as much as configured.
				if a.ContinueHex {
					j := i + len(a.Prefix)
					for ; j < len(line) && isHex(line[j]); j++ {
					}
					i = j - 1
				} else if a.ContinueUntilSpace {
					j := i + len(a.Prefix)
					for ; j < len(line) && !isSpace(line[j]); j++ {
					}
					i = j - 1
				} else if a.ContinueAll {
					break OUTER
				} else {
					i = i + len(a.Prefix) - 1
				}
				continue OUTER
			}
		}
		if i > keyCheckedTo && isKeyChar(b) {
			j := 0
			for ; i+j < len(line) && isKeyChar(line[i+j]); j++ {
			}
			if j >= 32 {
				i = i + j - 1
				continue OUTER
			}
			keyCheckedTo = i + j
		}
		// The ':' is for IPv6 or MAC addresses abcd:1234:abcd:1234.
		if i > hexCheckedTo && (isHex(b) || b == ':') {
			j := 0
			for ; i+j < len(line) && (isHex(line[i+j]) || line[i+j] == ':'); j++ {
			}
			if j >= 8 {
				i = i + j - 1
				continue OUTER
			}
			hexCheckedTo = i + j
		}
		if b < '0' || b > '9' {
			if w != nil {
				w.Write([]byte{b})
			}
			f.Write([]byte{b})
		}
	}
	return f.Sum64()
}

func isHex(v byte) bool {
	if v >= '0' && v <= '9' {
		return true
	}
	if v >= 'a' && v <= 'f' {
		return true
	}
	if v >= 'A' && v <= 'F' {
		return true
	}
	return false
}

func isSpace(v byte) bool {
	// We can't use unicode.isWhitespace because we are operating on bytes, not runes.
	// Just do some common cases, we can add more later if necessary.
	return v == ' ' || v == '\t' || v == '\r' || v == '\n'
}

func isKeyChar(v byte) bool {
	if v >= '0' && v <= '9' {
		return true
	}
	if v >= 'a' && v <= 'z' {
		return true
	}
	if v >= 'A' && v <= 'Z' {
		return true
	}
	return v == '_'
}

func HashLine(line []byte) int64 {
	normalized := CombinedRegexp.ReplaceAll(line, []byte{})
	return int64(hashBytes(normalized))
}
