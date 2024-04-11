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
	"regexp"
	"strings"
)

// NormalizationRegxp represents the information needed to replace an
// environment specific regex pattern from a log line e.g. timestamps.
type NormalizationRegxp struct {
	// The description of the normalization logic, must be in format <desc>
	// e.g. <mac_addr>. Avoid numbers or any other names that could be matched
	// by the subsequent regex patterns.
	Description string

	// The regexp for the normalization, use non capturing groups for
	// faster performance. This is because the regex engine wouldn't have
	// the overhead of allocating any memory to store the matched groups.
	Regexp string

	// Compiled is the compiled form of Regexp.
	Compiled *regexp.Regexp
}

var CombinedRegexpString string
var CombinedRegexp *regexp.Regexp

const (
	// The number of lines that will be chunked together for parallel processing
	// of the files.
	FileChunkSize = 10000

	// The number of days to query for passing logs.
	QueryDurationInDays = 30

	// The number of reference files to analyze.
	RefFileLimit = 15

	// The number of lines in a file that classifies it as a large target file.
	LargeTargetFileLines = 100000

	// The number of reference files to analyze for a large target file.
	LargeTargetFileRefFileLimit = 5

	// The limit on how many passing logs to read from BQ.
	// This is a higher limit than RefFileLimit to account for the runs that
	// may not contain the specific filepath.
	PassingLogsLimit = 30
)

var (
	// Normalization Regexes. This is order sensitive, use the more specific regex
	// e.g. IPV6 address on top and more generic ones e.g. decimals at the bottom.
	// If not observed, the regex pattern will invalidate the subsequent ones.
	// Make sure the description does not cause matches with subsequent regexes,
	// e.g. <ipv6_addr> will cause a match with number regex.
	NormalizationRegexps = []*NormalizationRegxp{
		{
			Description: "<timestamp_letter>",
			Regexp:      `(?:(Sat|Sun|Mon|Tue|Wed|Thu|Fri|Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec|UTC|PDT|PST)[,\s]+)`,
		},
		{
			// IPV6 address
			Description: "<ipv_addr>",
			Regexp:      `(?:([A-Fa-f0-9]{1,4}::?){1,7}[A-Fa-f0-9]{1,4})`,
		},
		{
			Description: "<mac_addr>",
			Regexp:      `(?:([A-Fa-f0-9]{2}[:-]){5}[A-Fa-f0-9]{2})`,
		},
		{
			Description: "<http_addr>",
			Regexp:      `(?:https?\:\S*)`,
		},
		{
			Description: "<local_dir>",
			Regexp:      `(?:\/[user|usr|tmp|dev|home|run|devices|lib|root]+\/\S*)`,
		},
		{
			Description: "<drone_name>",
			Regexp:      `(?:chromeos\d+-row\d+-\S*|chrome-bot@\S*)`,
		},
		{
			// Group any generic key, value pairs, e.g. SSID=<val>.
			Description: "<key_val_pair>",
			Regexp:      `(?:SSID=\S*)`,
		},
		{
			// hexdumps mainly in net.log files for connectivity tests.
			Description: "<hex_dump>",
			Regexp:      `(?:hexdump\(len=.*)`,
		},
		// TODO(b/288896588): Evaluate whether this generic pattern requires
		// cleaned up.
		{
			Description: "<key>",
			Regexp:      `(?:\w{32,})`,
		},
		{
			// Hexadecimal values can cause matches with actual words like
			// "beef" so we look at certain prefixes (e.g. 0x) or
			// postfixes (e.g. _) to limit the mismatches on shorter words.
			Description: "<hex_val>",
			Regexp:      `(?:0x[A-Fa-f0-9]+|[A-Fa-f0-9x]{8,}|[A-Fa-f0-9]{4,}[\-\_\'\]+|\:[A-Fa-f0-9]{4,})`,
		},
		{
			Description: "<number>",
			Regexp:      `(?:(-)?[0-9]+)`,
		},
	}
)

func init() {
	combined := []string{}
	for _, r := range NormalizationRegexps {
		r.Compiled = regexp.MustCompile(r.Regexp)
		combined = append(combined, r.Regexp)
	}
	CombinedRegexpString = "(?:" + strings.Join(combined, ")|(?:") + ")"
	CombinedRegexp = regexp.MustCompile(CombinedRegexpString)
}
