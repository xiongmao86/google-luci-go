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

package main

import (
	"fmt"
	"go/ast"
	"go/token"

	"go.chromium.org/luci/common/data/stringset"
)

type argState int

const (
	hasArgs argState = iota
	noArgs
	hasVararg
)

type mappedComp struct {
	name     string
	argState argState
	special  func(name string, extraArgs []ast.Expr) (newName string, argState argState, newExtraArgs []ast.Expr)
}

func (m *mappedComp) handle(soCall *ast.CallExpr, conveyImportName string) (adapted bool, err error) {
	comparisonID := selectorOrIdent(soCall.Args[1], conveyImportName)
	isMapped := m != nil

	// So(actual, ShouldSomething, original, expected, ...)
	// extraArgs contains "original, expected, ..."
	extraArgs := soCall.Args[2:]

	if isMapped && m.argState == noArgs && len(extraArgs) > 0 {
		return false, fmt.Errorf("unmappable comparison args (%q, %q)", comparisonID.Name, extraArgs)
	}

	// So( -> assert.Loosely(
	soCall.Fun = &ast.SelectorExpr{
		X:   &ast.Ident{Name: "assert"},
		Sel: &ast.Ident{Name: "Loosely"},
	}

	// assert.Loosely(actual, should.Whatever, original, expected, ...) ->
	// assert.Loosely(actual, should.Whatever)
	soCall.Args = soCall.Args[:2]

	if !isMapped {
		// assert.Loosely(actual, ShouldCustom) ->
		// assert.Loosely(actual, adapt.Convey(ShouldCustom)(original, expected, ...))
		soCall.Args[1] = &ast.CallExpr{
			Fun: &ast.CallExpr{
				Fun: &ast.SelectorExpr{
					X:   &ast.Ident{Name: "convey"},
					Sel: &ast.Ident{Name: "Adapt"},
				},
				Args: []ast.Expr{soCall.Args[1]},
			},
			Args: extraArgs,
		}
	} else {
		name := m.name
		argState := m.argState
		if m.special != nil {
			name, argState, extraArgs = m.special(name, extraArgs)
		}
		switch argState {
		case hasArgs:
			// assert.Loosely(actual, ShouldCustom) ->
			// assert.Loosely(actual, should.Mapped(original, expected, ...))
			soCall.Args[1] = &ast.CallExpr{
				Fun: &ast.SelectorExpr{
					X:   &ast.Ident{Name: "should"},
					Sel: &ast.Ident{Name: name},
				},
				Args: extraArgs,
			}

		case noArgs:
			// NOTE: This case with multiple expected args already returned an error up
			// top.
			// assert.Loosely(actual, ShouldThing) ->
			// assert.Loosely(actual, should.Mapped)
			soCall.Args[1] = &ast.SelectorExpr{
				X:   &ast.Ident{Name: "should"},
				Sel: &ast.Ident{Name: name},
			}

		case hasVararg:
			// assert.Loosely(actual, ShouldCustom, some, args...) ->
			// assert.Loosely(actual, should.Mapped(some, args...))
			soCall.Args[1] = &ast.CallExpr{
				Fun: &ast.SelectorExpr{
					X:   &ast.Ident{Name: "should"},
					Sel: &ast.Ident{Name: name},
				},
				Args:     extraArgs,
				Ellipsis: extraArgs[len(extraArgs)-1].End(),
			}
		}
	}

	// assert.Loosely(actual, ... -> assert.Loosely(t, actual, ...
	soCall.Args = append([]ast.Expr{&ast.Ident{Name: "t"}}, soCall.Args...)

	return !isMapped, nil
}

type assertionKey struct {
	pkg  string
	name string
}

var assertionMap = map[assertionKey]*mappedComp{
	{convey, "ShouldAlmostEqual"}:      {name: "AlmostEqual"},
	{convey, "ShouldBeBetween"}:        {name: "BeBetween"},
	{convey, "ShouldBeBetweenOrEqual"}: {name: "ShouldBeBetweenOrEqual"},
	{convey, "ShouldBeEmpty"}:          {name: "BeEmpty", argState: noArgs},
	{convey, "ShouldNotBeEmpty"}:       {name: "NotBeEmpty", argState: noArgs},
	{convey, "ShouldBeFalse"}:          {name: "BeFalse", argState: noArgs},
	{convey, "ShouldBeNil"}:            {name: "BeNil", argState: noArgs},
	{convey, "ShouldBeTrue"}:           {name: "BeTrue", argState: noArgs},
	{convey, "ShouldContain"}:          {name: "Contain"},
	{convey, "ShouldContainSubstring"}: {name: "ContainSubstring"},
	{convey, "ShouldEqual"}: {
		name: "Equal",
		special: func(name string, extraArgs []ast.Expr) (newName string, argState argState, newExtraArgs []ast.Expr) {
			if len(extraArgs) == 1 {
				arg := extraArgs[0]
				if ident, ok := arg.(*ast.Ident); ok && ident.Name == "nil" {
					// should.Equal(nil) does not work because it requires a type argument,
					// switch this to
					return "BeNil", noArgs, nil
				}
				if lit, ok := arg.(*ast.BasicLit); ok {
					if lit.Kind == token.INT && lit.Value == "0" {
						return "BeZero", noArgs, nil
					}
					if lit.Kind == token.STRING && len(lit.Value) == 2 {
						// covers "" and ``
						return "BeEmpty", noArgs, nil
					}
					return "Resemble", hasArgs, extraArgs
				}
			}
			return name, hasArgs, extraArgs
		}},
	{convey, "ShouldHaveLength"}: {name: "HaveLength"},
	{convey, "ShouldNotBeNil"}:   {name: "NotBeNil", argState: noArgs},
	{convey, "ShouldNotEqual"}:   {name: "NotEqual"},
	{convey, "ShouldResemble"}:   {name: "Resemble"},

	{convey, "ShouldBeGreaterOrEqualTo"}: {name: "BeGreaterThanOrEqualTo"},
	{convey, "ShouldBeGreaterThan"}:      {name: "BeGreaterThan"},
	{convey, "ShouldBeLessOrEqualTo"}:    {name: "BeLessThanOrEqualTo"},
	{convey, "ShouldBeLessThan"}:         {name: "BeLessThan"},

	{convey, "ShouldBeIn"}:       {name: "BeIn", argState: hasVararg},
	{convey, "ShouldNotBeIn"}:    {name: "NotBeIn", argState: hasVararg},
	{convey, "ShouldContain"}:    {name: "Contain"},
	{convey, "ShouldNotContain"}: {name: "NotContain"},

	{convey, "ShouldStartWith"}: {name: "HavePrefix"},
	{convey, "ShouldEndWith"}:   {name: "HaveSuffix"},

	{assertions, "ShouldResembleProto"}: {name: "Resemble"},
	{assertions, "ShouldErrLike"}:       {name: "ErrLike"},
	{assertions, "ShouldPanicLike"}:     {name: "PanicLike"},
	{assertions, "ShouldUnwrapTo"}:      {name: "ErrLike"},
}

// this is a set of adapted comparisons from the luci `assertions` library; if
// we encounter none of these while processing a file, we will attempt to remove
// `assertions` from the imports.
//
// Notably; the ShouldResembleProto family is all just should.Resemble now.
var adaptedAssertions = stringset.NewFromSlice(
	"ShouldBeLikeStatus",
	"ShouldBeRPCAborted",
	"ShouldBeRPCAlreadyExists",
	"ShouldBeRPCDeadlineExceeded",
	"ShouldBeRPCFailedPrecondition",
	"ShouldBeRPCInternal",
	"ShouldBeRPCInvalidArgument",
	"ShouldBeRPCNotFound",
	"ShouldBeRPCOK",
	"ShouldBeRPCPermissionDenied",
	"ShouldBeRPCUnauthenticated",
	"ShouldBeRPCUnknown",
	"ShouldContainErr",
	"ShouldHaveAppStatus",
	"ShouldHaveGRPCStatus",
	"ShouldHaveRPCCode",
	"ShouldResembleProtoJSON",
	"ShouldResembleProtoText",
)
