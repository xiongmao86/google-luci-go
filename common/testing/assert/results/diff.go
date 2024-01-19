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

package results

// diffIf is an interface representing a textual difference between two objects.
//
// It has two prototypical implementations:
// - a simple line-oriented diff with no colorized output
// - colorized output
//
// This interface is internal to the package for the time being because
// I don't know the exact shape of the API that I want to expose publicly is.
// Once it matures a bit, we can add other implementations.
type diffIf interface {
	// lines returns a list of lines.
	lines() []string

	// colorizedLines returns colorized lines.
	colorizedLines() []string
}
