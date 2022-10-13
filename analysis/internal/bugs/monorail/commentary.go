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

package monorail

import "strings"

type Commentary struct {
	// The comment body. This should be the most important information to surface
	// to the user, and appears first. Do not include leading or trailing new line
	// character.
	Body string
	// Text to appear in the footer of the comment, such as links to more information.
	// This information appears last. Do not include leading or trailing new line
	// character.
	Trailer string
}

// MergeCommentary merges commentary into one bug comment.
func MergeCommentary(cs ...Commentary) string {
	var bodies []string
	var trailers []string
	for _, c := range cs {
		if c.Body != "" {
			bodies = append(bodies, c.Body)
		}
		if c.Trailer != "" {
			trailers = append(trailers, c.Trailer)
		}
	}

	// Trailer content is packed together tightly.
	trailer := strings.Join(trailers, "\n")
	if trailer != "" {
		bodies = append(bodies, trailer)
	}

	// Bodies (and the final trailer) are separated by an empty line.
	return strings.Join(bodies, "\n\n")
}
