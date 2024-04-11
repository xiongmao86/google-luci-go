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
	"bytes"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"testing"
)

var line = "2024-02-06T04:50:06.788063Z INFO iioservice[730]: INFO iioservice: [sensor_service_impl.cc(426)] (2) OnSensorServiceDisconnect(): SensorDevice disconnected. ReceiverId: 29"

var lineBytes = []byte(line)

// func BenchmarkHash(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		hash(line)
// 	}
// }

// func BenchmarkHashBytes(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		hashBytes(lineBytes)
// 	}
// }

// func BenchmarkNormalizeThenHash(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		hash(NormalizeByReplace(line))
// 	}
// }

// func BenchmarkNormalizeThenHashBytes(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		hashBytes(NormalizeByReplaceBytes(lineBytes))
// 	}
// }

// func BenchmarkNormalizeCombinedThenHash(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		hash(NormalizeByReplace(line))
// 	}
// }

// func BenchmarkNormalizeCombinedThenHashBytes(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		hashBytes(NormalizeByReplaceBytes(lineBytes))
// 	}
// }

// func BenchmarkNormalizeAndHash(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		NormalizeAndHash(lineBytes)
// 	}
// }

// func BenchmarkNormalizeAndHashNumbersOnly(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		NormalizeAndHashNumbersOnly(lineBytes)
// 	}
// }

// func BenchmarkNormalizeAndHashNumbersOnlyCustomParser(b *testing.B) {
// 	for n := 0; n < b.N; n++ {
// 		NormalizeAndHashNumbersOnlyCustomParser(lineBytes)
// 	}
// }

func TestCombined(t *testing.T) {
	combined := []string{}
	for _, r := range NormalizationRegexps {
		combined = append(combined, r.Regexp)
	}
	t.Fatal("(?:" + strings.Join(combined, ")|(?:") + ")")

}

var result []uint64

func BenchmarkNormalizeAndHashCustomParser(b *testing.B) {
	f, err := os.Open("/usr/local/google/home/mwarton/experiments/fm_index/log.txt")
	if err != nil {
		b.Fatalf("Failed to open log file: %s", err)
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		b.Fatalf("Failed to read log file: %s", err)
	}
	var r []uint64
	for n := 0; n < b.N; n++ {
		r = []uint64{}
		lines := bytes.Split(content, []byte("\n"))
		for _, line := range lines {
			r = append(r, NormalizeAndHashCustomParser(nil, line))
		}
		sort.Slice(r, func(i, j int) bool { return i < j })
	}
	fmt.Printf("slice has %d entries (%d bytes)", len(r), len(r)*8)
	result = r
}

func TestNormalizeAndHashCustomParser(t *testing.T) {
	cases := []struct {
		input  string
		output string
	}{
		{"", ""},
		{"abcdef", "abcdef"},
		{"1234", ""},
		{"hello1234goodbye", "hellogoodbye"},
		{"Sat 3 Feb 4:00PST message", "   : message"},
		{"address: http://www.google.com/123abcihdks.tmp 200 OK", "address:   OK"},
		{"file: /tmp/20240302-shdkasnc.tar.gz 15MB", "file:  MB"},
		{"net stuff hexdump(len=16 ABCD 1234 FDBC 9876)", "net stuff "},
		{"hex number 0x12345678ABCDEFabcdefand done", "hex number nd done"},
		{"ipv6 address: ab:12:ab:cd:ef:34", "ipv address: "},
		{"key is abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_0123456789, use it wisely", "key is , use it wisely"},
		{"2024-02-06T04:50:06.788063Z INFO iioservice[730]: INFO iioservice: [sensor_service_impl.cc(426)] (2) OnSensorServiceDisconnect(): SensorDevice disconnected. ReceiverId: 29", "--T.Z INFO iioservice[]: INFO iioservice: [sensor_service_impl.cc()] () OnSensorServiceDisconnect(): SensorDevice disconnected. ReceiverId: "},
	}

	for i, c := range cases {
		t.Run(fmt.Sprintf("case %d", i), func(t *testing.T) {
			s := &strings.Builder{}
			NormalizeAndHashCustomParser(s, []byte(c.input))
			if s.String() != c.output {
				t.Errorf("NormalizeAndHashCustomParser(%q): got %s, want %s", c.input, s.String(), c.output)
			}
		})
	}

}
