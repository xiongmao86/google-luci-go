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

package artifacts

import (
	"bytes"
	"hash/fnv"
	"regexp"
	"strings"
)

type NormalizationRegxp struct {
	Description string
	Regexp      *regexp.Regexp
}

var (
	// Normalization Regexes. This is order sensitive, use the more specific regex
	// e.g. IPV6 address on top and more generic ones e.g. decimals at the bottom.
	// If not observed, the regex pattern will invalidate the subsequent ones.
	// Make sure the description does not cause matches with subsequent regexes,
	// e.g. <ipv6_addr> will cause a match with number regex.
	NormalizationRegexps = []NormalizationRegxp{
		{
			Description: "<timestamp_letter>",
			Regexp:      regexp.MustCompile(`(?:(Sat|Sun|Mon|Tue|Wed|Thu|Fri|Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec|UTC|PDT|PST)[,\s]+)`),
		},
		{
			// IPV6 address
			Description: "<ipv_addr>",
			Regexp:      regexp.MustCompile(`(?:([A-Fa-f0-9]{1,4}::?){1,7}[A-Fa-f0-9]{1,4})`),
		},
		{
			Description: "<mac_addr>",
			Regexp:      regexp.MustCompile(`(?:([A-Fa-f0-9]{2}[:-]){5}[A-Fa-f0-9]{2})`),
		},
		{
			Description: "<http_addr>",
			Regexp:      regexp.MustCompile(`(?:https?\:\S*)`),
		},
		{
			Description: "<local_dir>",
			Regexp:      regexp.MustCompile(`(?:\/[user|usr|tmp|dev|home|run|devices|lib|root]+\/\S*)`),
		},
		{
			Description: "<drone_name>",
			Regexp:      regexp.MustCompile(`(?:chromeos\d+-row\d+-\S*|chrome-bot@\S*)`),
		},
		{
			// Group any generic key, value pairs, e.g. SSID=<val>.
			Description: "<key_val_pair>",
			Regexp:      regexp.MustCompile(`(?:SSID=\S*)`),
		},
		{
			// hexdumps mainly in net.log files for connectivity tests.
			Description: "<hex_dump>",
			Regexp:      regexp.MustCompile(`(?:hexdump\(len=.*)`),
		},
		// TODO(b/288896588): Evaluate whether this generic pattern requires
		// cleaned up.
		{
			Description: "<key>",
			Regexp:      regexp.MustCompile(`(?:\w{32,})`),
		},
		{
			// Hexadecimal values can cause matches with actual words like
			// "beef" so we look at certain prefixes (e.g. 0x) or
			// postfixes (e.g. _) to limit the mismatches on shorter words.
			Description: "<hex_val>",
			Regexp:      regexp.MustCompile(`(?:0x[A-Fa-f0-9]+|[A-Fa-f0-9x]{8,}|[A-Fa-f0-9]{4,}[\-\_\'\]+|\:[A-Fa-f0-9]{4,})`),
		},
		{
			Description: "<number>",
			Regexp:      regexp.MustCompile(`(?:(-)?[0-9]+)`),
		},
	}
)

func extractFirstLine(input string) string {
	if i := strings.IndexByte(input, '\n'); i >= 0 {
		return input[:i]
	}
	return input // Return the entire input if no newline is found
}

// NormalizeAndHash takes a string and an array of NormalizationRegxp and
// removes any matches of each regex in sequence, then hashes the resulting
// string with FNV-1a 64-bit hash and returns the hash.
func NormalizeAndHash(input string) (hash uint64, nextIndex int, debug string) {
	normalized := extractFirstLine(input)
	nextIndex = len(normalized)
	for _, r := range NormalizationRegexps {
		normalized = r.Regexp.ReplaceAllString(normalized, "")
	}

	h := fnv.New64a()
	h.Write([]byte(normalized))
	return h.Sum64(), nextIndex, normalized
}

// Number and hex matching
// Match A-Fa-f0-9:-_'
// If preceeding chars are 0x we always have a match
// If only 0-9 we always have a match
// Otherwise must be at least 8 chars long

type PrefixMatcher struct {
	Prefix                 []byte
	ConsumeUntilWhitespace bool
	ConsumeUntilEndOfLine  bool
}

// Path etc. matching we look for a prefix, then continue discarding characters
// until next whitespace char (or in one case, end of line)
var exactMatchers = []string{
	"Sat",
	"Sun",
	"Mon",
	"Tue",
	"Wed",
	"Thu",
	"Fri",
	"Jan",
	"Feb",
	"Mar",
	"Apr",
	"May",
	"Jun",
	"Jul",
	"Aug",
	"Sep",
	"Oct",
	"Nov",
	"Dec",
	"UTC",
	"PDT",
	"PST",
}

var untilWhitespaceMatchers = []string{
	"http:",
	"https:",
	"/user/",
	"/usr/",
	"/tmp/",
	"/dev/",
	"/home/",
	"/run/",
	"/devices/",
	"/lib/",
	"/root/",
	"chrome-bot@",
	"chromeos",
	"SSID=",
}

var untilEndOfLineMatchers = []string{
	"hexdump(len=",
}

var combinedMatchers = [][]PrefixMatcher{}

func init() {
	for i := 0; i < 256; i++ {
		combinedMatchers = append(combinedMatchers, []PrefixMatcher{})
	}
	addMatchers(exactMatchers, false, false)
	addMatchers(untilWhitespaceMatchers, true, false)
	addMatchers(untilEndOfLineMatchers, false, true)
}

func addMatchers(matchers []string, consumeUntilWhitespace, consumeUntilEndOfLine bool) {
	for _, m := range matchers {
		if len(m) < 2 { // Must have at least two characters for the map keys
			panic("Matcher string must have at least 2 characters.")
		}
		next := 0
		for i := range m {
			if i != next {
				panic("Matcher string prefix has multi-byte character.  This is not supported by the matching algorithm.")
			}
			next++
		}

		bs := []byte(m)
		r1 := m[0]

		if combinedMatchers[r1] == nil {
			combinedMatchers[r1] = []PrefixMatcher{}
		}

		combinedMatchers[r1] = append(combinedMatchers[r1], PrefixMatcher{
			Prefix:                 bs,
			ConsumeUntilWhitespace: consumeUntilWhitespace,
			ConsumeUntilEndOfLine:  consumeUntilEndOfLine,
		})
	}
}

func isNumber(b byte) bool {
	return b >= '0' && b <= '9'
}

func isHexChar(b byte) bool {
	return (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isNumberAssociatedSymbol(b byte) bool {
	return b == ':' || b == '-' || b == '_'
}

func isNumberHexOrAssociatedSymbol(b byte) bool {
	return isNumber(b) || isHexChar(b) || isNumberAssociatedSymbol(b) || b == 'x'
}

// NormalizeAndHashFast takes a string and removes common patterns like timestamps,
// IP addresses, and numbers in a single pass, then hashes the remaining
// characters using FNV-1a 64-bit hash.  It is intended to be a more performant
// version of NormalizeAndHash for the common case where there are many
// non-matching characters.
func NormalizeAndHashFast(inputString string) (hash uint64, nextIndex int, debug string) {
	// dbg := strings.Builder{}
	h := fnv.New64a()
	input := []byte(inputString)

	type PrefixMatcherWithIndex struct {
		PrefixMatcher
		Index int
	}

	consumed := 0
	i := 0
	for ; i < len(input) && input[i] != '\n'; i++ {
		if isNumberHexOrAssociatedSymbol(input[i]) {
			firstDigit := -1
			firstHexChar := -1
			firstSymbol := -1
			j := i
			for ; j < len(input) && isNumberHexOrAssociatedSymbol(input[j]); j++ {
				if isNumber(input[j]) && firstDigit == -1 {
					firstDigit = j - i
				} else if isHexChar(input[j]) && firstHexChar == -1 {
					firstHexChar = j - i
				} else if isNumberAssociatedSymbol(input[j]) && firstSymbol == -1 {
					firstSymbol = j - i
				}
			}
			length := j - i
			if (firstDigit != -1 && firstHexChar == -1) ||
				(firstHexChar != -1 && input[i] == '0' && input[i+1] == 'x') ||
				(firstHexChar != -1 && firstSymbol >= 2 && length > 4) ||
				(firstHexChar != -1 && length >= 8) {
				// dbg.Write(input[consumed:i])
				h.Write(input[consumed:i])
				i = j - 1
				consumed = j
				continue
			}
		}
		if matchers := combinedMatchers[input[i]]; matchers != nil {
			for _, matcher := range matchers {
				if bytes.HasPrefix(input[i:], matcher.Prefix) {
					// dbg.Write(input[consumed:i])
					h.Write(input[consumed:i])
					i += len(matcher.Prefix)
					if matcher.ConsumeUntilEndOfLine {
						for ; i < len(input); i++ {
							if input[i] == '\n' {
								break
							}
						}
						return h.Sum64(), i, "" // dbg.String()
					} else if matcher.ConsumeUntilWhitespace {
						for ; i < len(input); i++ {
							if input[i] == ' ' || input[i] == '\t' {
								break
							}
						}
					}
					consumed = i
				}
			}
		}
	}
	if consumed < i {
		// dbg.Write(input[consumed:i])
		h.Write(input[consumed:i])
	}
	return h.Sum64(), len(input), "" // dbg.String()
}
