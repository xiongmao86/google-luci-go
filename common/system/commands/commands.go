// Copyright 2022 The LUCI Authors.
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

// Package commands contains functions for quoting arguments to commands.
package commands

// QuoteUnix takes a string representing a single argument and returns a string
// quoted correctly for any POSIX-compatible shell.
//
// The value of QuoteUnix(s) is valid UTF-8 if and only if s is valid UTF-8.
// The proof of this fact is left as an exercise to the reader.
//
// See https://pubs.opengroup.org/onlinepubs/9699919799/utilities/V3_chap02.html#tag_18_05_02 for details.
func QuoteUnix(args ...string) string {
	out := []byte{}
	for i, s := range args {
		if i != 0 {
			out = append(out, ' ')
		}
		out = append(out, '"')
		for _, ch := range []byte(s) {
			switch ch {
			// According to the documentation, inside a POSIX shell only five characters
			// may be quoted inside a double-quoted string. The extra character is the newline.
			// However, quoting or failing to quote the newline does not affect the semantics of
			// the string literal, so we do not do it to reduce the length of the output string.
			case '"', '`', '$', '\\':
				out = append(out, '\\', ch)
			default:
				out = append(out, ch)
			}
		}
		out = append(out, '"')
	}
	return string(out)
}
