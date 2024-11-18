// Copyright 2019 The LUCI Authors.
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
	"testing"

	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func BenchmarkNormalizeAndHash(b *testing.B) {
	input := `2024-07-11T12:34:56.789Z INFO This is a test log line with an IPv6 address fe80::1 and a MAC address 00:11:22:33:44:55 and a number 12345 and a hex value 0xdeadbeef and a URL https://example.com/path/to/resource and a local file /tmp/foo.txt and a drone name chromeos123-row456-foobar and SSID=mywifi and a long key aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa`
	for i := 0; i < b.N; i++ {
		NormalizeAndHash(input)
	}
}

func BenchmarkNormalizeAndHashEmpty(b *testing.B) {
	input := ""
	for i := 0; i < b.N; i++ {
		NormalizeAndHash(input)
	}

}

func BenchmarkNormalizeAndHashShort(b *testing.B) {
	input := "short"
	for i := 0; i < b.N; i++ {
		NormalizeAndHash(input)
	}
}

func BenchmarkNormalizeAndHashLong_Match(b *testing.B) {
	input := "2024/07/31 14:11:05.058452] [0056:0065:0xABC123] Sat Jul 3 01:25:29 PDT 2021 --- running command in /tmp/tast/run/run_dir -- foo@example.com  chromeos1234-row1234-abcdef 192.168.0.1 fe80::1 SSID=mywifi 0xdeadbeef aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for i := 0; i < b.N; i++ {
		NormalizeAndHash(input)
	}
}

func BenchmarkNormalizeAndHashLong_NoMatch(b *testing.B) {
	input := `This is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexps`
	for i := 0; i < b.N; i++ {
		NormalizeAndHash(input)
	}
}

func BenchmarkNormalizeAndHashFastEmpty(b *testing.B) {
	input := ""
	for i := 0; i < b.N; i++ {
		NormalizeAndHashFast(input)
	}
}

func BenchmarkNormalizeAndHashFastShort(b *testing.B) {
	input := "short"
	for i := 0; i < b.N; i++ {
		NormalizeAndHashFast(input)
	}
}

func BenchmarkNormalizeAndHashFast(b *testing.B) {
	input := `2024-07-11T12:34:56.789Z INFO This is a test log line with an IPv6 address fe80::1 and a MAC address 00:11:22:33:44:55 and a number 12345 and a hex value 0xdeadbeef and a URL https://example.com/path/to/resource and a local file /tmp/foo.txt and a drone name chromeos123-row456-foobar and SSID=mywifi and a long key aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa`
	for i := 0; i < b.N; i++ {
		NormalizeAndHashFast(input)
	}
}

func BenchmarkNormalizeAndHashFastLong_Match(b *testing.B) {
	input := "2024/07/31 14:11:05.058452] [0056:0065:0xABC123] Sat Jul 3 01:25:29 PDT 2021 --- running command in /tmp/tast/run/run_dir -- foo@example.com  chromeos1234-row1234-abcdef 192.168.0.1 fe80::1 SSID=mywifi 0xdeadbeef aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for i := 0; i < b.N; i++ {
		NormalizeAndHashFast(input)
	}
}

func BenchmarkNormalizeAndHashFastLong_NoMatch(b *testing.B) {
	input := `This is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexps`
	for i := 0; i < b.N; i++ {
		NormalizeAndHashFast(input)
	}
}

func TestNormalizeAndHashFunctions(t *testing.T) {
	testCases := []struct {
		name  string
		input string
	}{
		{"Empty", ""},
		{"Short", "short"},
		// This test case is actually incorrect with the regexes - 0056:0065:0xABC123 becomes xABC instead
		// of being eliminated entirely.  The fast version of the function is correct.
		// {"Long with Matches", "2024/07/31 14:11:05.058452] [0056:0065:0xABC123] Sat Jul 3 01:25:29 PDT 2021 --- running command in /tmp/tast/run/run_dir -- foo@example.com  chromeos1234-row1234-abcdef 192.168.0.1 fe80::1 SSID=mywifi 0xdeadbeef aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		{"Long without Matches", `This is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexpsThis is a long string without any patterns that match NormalizationRegexps`},
		{"With multi-byte UTF-8 characters", "This is a test with multi-byte UTF-8 characters like ✓ and こんにちは"},
		{"Realistic Log Line", `2024-07-11T12:34:56.789Z INFO This is a test log line with an IPv6 address fe80::1 and a MAC address 00:11:22:33:44:55 and a number 12345 and a hex value 0xdeadbeef and a URL https://example.com/path/to/resource and a local file /tmp/foo.txt and a drone name chromeos123-row456-foobar and SSID=mywifi and a long key aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa`},
		{"Timestamp", "2024-07-31T14:11:05.058452Z INFO"},
		{"IPv6 Address", "fe80::1 text"},
		{"MAC Address", "00:11:22:33:44:55 text"},
		{"HTTP Address", "https://example.com text"},
		{"Local Directory", "/tmp/foo.txt text"},
		{"Drone Name", "chromeos123-row456-foobar text"},
		{"Key-Value Pair", "SSID=mywifi text"},
		{"Hex Dump", "hexdump(len=123) text"},
		{"Long Key", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa text"},
		{"Hex Value", "0xdeadbeef text"},
		{"Number", "12345 text"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			hash1, nextIndex1, _ := NormalizeAndHash(tc.input)
			hash2, nextIndex2, _ := NormalizeAndHashFast(tc.input)

			// assert.That(t, normalized, should.Equal(debug))
			assert.Loosely(t, hash1, should.Equal(hash2))
			assert.Loosely(t, nextIndex1, should.Equal(nextIndex2))
		})
	}
}
