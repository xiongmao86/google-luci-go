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

package base128

// DecodedLen returns the number of bytes `encLen` encoded bytes decodes to.
func DecodedLen(encLen int) int {
	return (encLen * 7) / 8
}

// EncodedLen returns the number of bytes that `dataLen` bytes will encode to.
func EncodedLen(dataLen int) int {
	return (((dataLen * 8) + 6) / 7)
}

func writeByte(dst []byte, offset int, bitOffset int, val byte) {
	if bitOffset <= 0 {
		panic("offset too low")
	}
	if bitOffset > 7 {
		panic("offset too high")
	}
	dst[offset] |= (val >> bitOffset) & 0b_0111_1111
	mask := byte(0b_0000_0001 << bitOffset) - 1
	dst[offset+1] |= (val & mask) << (7 - bitOffset)
}

func encode(dst []byte, src []byte) int {
	ret := EncodedLen(len(src))
	if len(dst) < ret {
		panic("dst has insufficient length")
	}
	dst = dst[:0]
	whichByte := uint(1)
	bufByte := byte(0)
	for _, value := range src {
		dst = append(dst, bufByte|(value>>whichByte))
		bufByte = (value&(1<<whichByte) - 1) << (7 - whichByte)
		if whichByte == 7 {
			dst = append(dst, bufByte)
			bufByte = 0
			whichByte = 0
		}
		whichByte++
	}
	dst = append(dst, bufByte)
	if err := Validate(dst); err != nil {
		panic(err)
	}
	return ret
}
