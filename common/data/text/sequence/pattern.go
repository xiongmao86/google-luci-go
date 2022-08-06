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

// Package sequence implements matching for sequences of strings.
package sequence

import (
	"regexp"
	"strings"

	"go.chromium.org/luci/common/errors"
)

// Matcher is a single element of a Pattern and can match a single element in
// a sequence.
//
// There are also two 'special' Matchers:
//   * Ellipsis - Unconditionally matches zero or more elements in a sequence.
//   * Edge - Matches the beginning or end of a sequence with zero-width.
type Matcher interface {
	Matches(tok string) bool
}

// Pattern is a group of Matchers which can be matched against a string
// sequence.
type Pattern []Matcher

// ParseRegLiteral parses `token` as either a regex or literal matcher.
//
// If `token` starts and ends with `/` it's contents is parsed as
// a RegexpMatcher, otherwise `token` is returned as a LiteralMatcher.
func ParseRegLiteral(token string) (Matcher, error) {
	if strings.HasPrefix(token, "/") && strings.HasSuffix(token, "/") {
		pat, err := regexp.Compile(token[1 : len(token)-1])
		if err != nil {
			return nil, errors.Annotate(err, "invalid regexp").Err()
		}
		return RegexpMatcher{pat}, nil
	}
	return LiteralMatcher(token), nil
}

// NewPattern returns a Pattern from a series of tokens.
//
// Tokens can be:
//   * "/a regex/" - A regular expression surrounded by slashes.
//   * "..." - An Ellipsis which matches any number of sequence entries.
//   * "^" at index 0 - Zero-width matches at the beginning of the sequence.
//   * "$" at index -1 - Zero-width matches at the end of the sequence.
//   * "=string" - Literally match anything after the "=". Allows escaping
//     special strings, e.g. "=/regex/", "=...", "=^", "=$", "==something".
//   * "any other string" - Literally match without escaping.
func NewPattern(patternTokens ...string) (Pattern, error) {
	if len(patternTokens) == 0 {
		return nil, nil
	}
	ret := make(Pattern, len(patternTokens))

	prevEllipsis := false
	for i, p := range patternTokens {
		if strings.HasPrefix(p, "=") {
			ret[i] = LiteralMatcher(p[1:])
		} else if strings.HasPrefix(p, "/") && strings.HasSuffix(p, "/") {
			pat, err := regexp.Compile(p[1 : len(p)-1])
			if err != nil {
				return nil, errors.Annotate(err, "invalid regexp (i=%d)", i).Err()
			}
			ret[i] = RegexpMatcher{pat}
		} else if p == "..." {
			ret[i] = Ellipsis
		} else if p == "^" {
			if i != 0 {
				return nil, errors.Reason("cannot use `^` for Edge except at beginning (i=%d)", i).Err()
			}
			ret[i] = Edge
		} else if p == "$" {
			if i != len(patternTokens)-1 {
				return nil, errors.Reason("cannot use `$` for Edge except at end (i=%d)", i).Err()
			}
			ret[i] = Edge
		} else {
			ret[i] = LiteralMatcher(p)
		}
		if ret[i] == Ellipsis {
			if prevEllipsis {
				return nil, errors.Reason("cannot have multiple Ellipsis in a row (i=%d)", i).Err()
			}
			prevEllipsis = true
		} else {
			prevEllipsis = false
		}
		if ret[i] == Edge && (i > 0 && i < len(patternTokens)-1) {
			return nil, errors.Reason("cannot have Edge in the middle of a Pattern (i=%d)", i).Err()
		}
	}

	return ret, nil
}

type ellipsis struct{}

func (ellipsis) Matches(tok string) bool { panic("don't call Ellipsis.Matches") }

type edge struct{}

func (edge) Matches(tok string) bool { panic("don't call Edge.Matches") }

var (
	// Ellipsis is a special Pattern Matcher which matches any number of tokens of
	// arbitrary length.
	Ellipsis = ellipsis{}

	// Edge is a special 0-width Pattern Matcher which only matches at the
	// beginning or the end of a command.
	Edge = edge{}
)

// LiteralMatcher matches a sequence element with exactly this content.
type LiteralMatcher string

// Matches implements Matcher.
func (l LiteralMatcher) Matches(tok string) bool {
	return (string)(l) == tok
}

// RegexpMatcher matches a sequence element with this Regexp.
type RegexpMatcher struct{ R *regexp.Regexp }

// Matches implements Matcher.
func (r RegexpMatcher) Matches(tok string) bool {
	return r.R.MatchString(tok)
}

// In checks this pattern against the given Command.
//
// If this Pattern is malformed, this panics. Use NewPattern to avoid this.
//
// By default In matches the pattern sequence anywhere; You can constrain
// this by setting Edge at the start or end of the pattern.
//
// Examples (return true):
//
//   c := []string{"foo", "bar", "baz"}
//   NewPattern("foo").In(c...)
//   NewPattern("/a/").In(c...)
//   NewPattern("foo", "bar").In(c...)
//   NewPattern("/o$/", "bar", "/^b/").In(c...)
//
//   c := []string{"foo", "monkey", "stuff", "bar"}
//   NewPattern("foo", "...", "bar").In(c...)
//
//   c := []string{"foo", "bar"}
//   NewPattern("foo", "...", "bar").In(c...)
//
//   c := Command{"foo", "bar", "bar", "baz"}
//   NewPattern(Edge, "bar", "baz").In(Edge, "bar", "baz") // false
//   c.In("bar", "baz", Edge) // true
func (p Pattern) In(cmd ...string) bool {
	if len(p) == 0 {
		return true
	}

	// Ellipsis and Edge have a minimum width of 0, everything else has a match
	// size of 1 slot. Do a pass over matchers to calculate the number of slots
	// required to match `p[i:]`.
	minSlotsCount := 0
	minSlots := make([]int, len(p))
	prevEllipsis := false
	for i, matcher := range p {
		isEdge := matcher == Edge
		isEllipsis := matcher == Ellipsis
		if isEdge && i > 0 && i < len(p)-1 {
			panic(errors.Reason("cannot have Edge in the middle of a Pattern (i=%d)", i).Err())
		}
		if isEllipsis {
			if prevEllipsis {
				panic(errors.Reason("cannot have multiple Ellipsis in a row (i=%d)", i).Err())
			}
			prevEllipsis = true
		} else {
			prevEllipsis = false
		}
		if !isEllipsis && !isEdge {
			minSlotsCount++
		}
		minSlots[len(minSlots)-1-i] = minSlotsCount
	}
	// If p looked like ['a', 'b', ..., 'c'], minSlots now looks like:
	// [3, 2, 1, 1]

	var cachedMatchesSeq func(pOffset, cmdOffset int) bool

	matchesPattern := func(pOffset, cmdOffset int) bool {
		maxSlot := len(cmd) - minSlots[pOffset]
		if maxSlot < cmdOffset {
			return false
		}

		for cmdIdx := cmdOffset; cmdIdx < maxSlot+1; cmdIdx++ {
			numMatched := 0
			matches := true
			for matcherIdx := pOffset; matcherIdx < len(p); matcherIdx++ {
				matcher := p[matcherIdx]

				if matcher == Edge {
					if cmdIdx == 0 || cmdIdx == len(cmd)-1 {
						continue
					}
					return false
				}

				// If this is Ellipsis we consume it, and try matching the rest of the
				// matchers against the rest of the sequence at every offset.
				if matcher == Ellipsis {
					for startIdx := cmdOffset + numMatched; startIdx < len(cmd); startIdx++ {
						if cachedMatchesSeq(matcherIdx+1, startIdx) {
							return true
						}
					}
					return false
				}

				if !matcher.Matches(cmd[cmdIdx+numMatched]) {
					matches = false
					break
				}
				numMatched++
			}
			if matches {
				return true
			}
		}
		return false
	}

	// Since we have Ellipsis which can match any number of positions, including
	// zero, we memoize _matches_seq to avoid doing duplicate checks. This caps
	// the runtime of this matcher at O(len(matchers) * len(cmd)); Otherwise this
	// would be quadratic on cmd.
	type cacheKey struct {
		pOffset   int
		cmdOffset int
	}
	cache := map[cacheKey]bool{}

	cachedMatchesSeq = func(pOffset, cmdOffset int) bool {
		key := cacheKey{pOffset, cmdOffset}
		if ret, ok := cache[key]; ok {
			return ret
		}
		ret := matchesPattern(pOffset, cmdOffset)
		cache[key] = ret
		return ret
	}

	return cachedMatchesSeq(0, 0)
}
