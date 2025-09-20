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

package builder

// LikelyCompressedExtensions is the default list of likely compressed extensions.
//
// Used if Options.LikelyCompressedExtensions is nil.
var LikelyCompressedExtensions = []string{
	// Archives.
	".7z",
	".apk",
	".bz2",
	".cab",
	".dmg",
	".egg",
	".epub",
	".gz",
	".jar",
	".lz",
	".lzma",
	".lzo",
	".pea",
	".rar",
	".rz",
	".s7z",
	".tbz2",
	".tgz",
	".tlz",
	".war",
	".whl",
	".xpi",
	".xz",
	".z",
	".zip",
	".zipx",

	// Images with (possibly optional) compression, which we assume is enabled.
	".arw",
	".cr2",
	".dng",
	".gif",
	".jpeg",
	".jpg",
	".nef",
	".orf",
	".pef",
	".pgf",
	".png",
	".raf",
	".rw2",
	".srw",
	".tiff",
	".webp",

	// Containers with usually compressed video/audio.
	".aac",
	".alac",
	".avi",
	".flac",
	".gifv",
	".m4p",
	".m4v",
	".mka",
	".mkv",
	".mov",
	".mp3",
	".mp4",
	".mpg",
	".ogg",
	".qt",
	".vob",
	".webm",
	".wma",
	".wmv",
}
