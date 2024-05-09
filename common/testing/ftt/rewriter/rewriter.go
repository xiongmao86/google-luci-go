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

// Rewriter will take one or more existing Go test files on the command-line and
// rewrite "goconvey" tests in them to use
// go.chromium.org/luci/common/testing/ftt.
//
// This makes the following changes:
//   - Converts all Convey function calls to ftt.Convey/ConveyNow calls. If test
//     functions have `t.Parallel()` in them, this will convert to Convey calls
//     (parallel suites) and if not, this will convert to ConveyNow calls
//     (serial suites). If this cannot determine if the outer call context is
//     parallel, this defaults to ConveyNow. This also attempts to rewrite
//     the callback from `func() {...}` to `func(t *ftt.Test) {...}`. If the
//     test already had an explicit context variable (e.g. `func(c C)`), this
//     will preserve that name.
//   - Removes dot-imported convey.
//   - Adds import for github.com/smarty/assertions/should, and rewrites
//     built-in convey assertions to use these.
//   - Rewrites So and SoMsg calls.
//
// Note that 'fancy' uses of Convey/So will likely be missed by this tool, and
// will require hand editing... however this does complete successfully for all
// code in luci-go, infra and infra_internal at the time of writing.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"log"
	"os"
	"strings"

	"go.chromium.org/luci/common/data/stringset"
	"golang.org/x/tools/go/ast/astutil"
)

type file struct {
	localConveyImport string
	ast               *ast.File
}

const convey = "github.com/smartystreets/goconvey/convey"
const ftt = "go.chromium.org/luci/common/testing/ftt"
const should = "go.chromium.org/luci/common/testing/truth/should"
const assert = "go.chromium.org/luci/common/testing/truth/assert"
const adapt = "go.chromium.org/luci/common/testing/truth/convey"
const assertions = "go.chromium.org/luci/common/testing/assertions"

// this is a set of adapted comparisons from the `assertions` library; if we
// encounter none of these while processing a file, we will attempt to remove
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

func eachFile(cb func(fset *token.FileSet, fil *ast.File) bool) {
	for _, fname := range flag.Args() {
		fset := token.NewFileSet()

		dat, err := os.ReadFile(fname)
		if err != nil {
			log.Fatal(err)
		}

		fil, err := parser.ParseFile(fset, fname, dat, parser.ParseComments)
		if err != nil {
			log.Fatal(err)
		}

		if astutil.UsesImport(fil, convey) {
			log.Println("REWRITE", fname)
			if !cb(fset, fil) {
				return
			}
		}
	}
	return
}

func isTestFunction(n ast.Node) *ast.FuncDecl {
	if fn, ok := n.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Test") {
		return fn
	}
	return nil
}

func isConveyCall(c ast.Node, selectorNames []string, target string) (*ast.CallExpr, string) {
	if exp, ok := c.(*ast.ExprStmt); ok {
		if call, ok := exp.X.(*ast.CallExpr); ok {
			for _, selName := range selectorNames {
				if selName == "." {
					if fun, ok := call.Fun.(*ast.Ident); ok && fun.Name == target {
						return call, target
					}
				} else if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == selName && sel.Sel.Name == target {
						return call, target
					}
				}
			}
		}
	}
	return nil, ""
}

// selectorOrIdent looks to see if `c` is either
//
//   - an ast.Ident, if "." is in `importNames` OR
//   - an ast.SelectorExpr whose .X is an Ident matching one of the `importNames`
//
// If either matches, returns the *ast.Ident.
// Otherwise returns &ast.Ident{}.
func selectorOrIdent(c ast.Node, importName string) *ast.Ident {
	if importName != "" {
		if importName == "." {
			if ident, ok := c.(*ast.Ident); ok {
				return ident
			}
		} else if sel, ok := c.(*ast.SelectorExpr); ok {
			if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == importName {
				return sel.Sel
			}
		}
	}
	return &ast.Ident{}
}

func hasTParallel(fset *token.FileSet, f *ast.BlockStmt) bool {
	for _, stmt := range f.List {
		exprStmt, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}

		call, ok := exprStmt.X.(*ast.CallExpr)
		if !ok || len(call.Args) > 0 {
			continue
		}

		selExpr, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			continue
		}

		t, ok := selExpr.X.(*ast.Ident)
		if !ok {
			continue
		}

		if t.Name == "t" && selExpr.Sel.Name == "Parallel" {
			return true
		}
	}

	return false
}

func getImportName(fset *token.FileSet, f *ast.File, pkg string) string {
	for _, imp := range f.Imports {
		if imp.Path.Value == fmt.Sprintf(`"%s"`, convey) {
			if imp.Name != nil {
				// user set some name or ".", return that
				return imp.Name.Name
			}
			// assume the package name is the last bit after the /... not actually
			// correct, but close enough for the two packages we care about, convey
			// and assertions.
			toks := strings.Split(pkg, "/")
			return toks[len(toks)-1]
		}
	}
	return ""
}

func rewrite(fset *token.FileSet, f *ast.File) (warned bool) {
	conveyImportName := getImportName(fset, f, convey)
	assertionsImportName := getImportName(fset, f, assertions)

	needAssertions := false
	adaptedAssertions := stringset.New(0)

	// We explicitly loop through declarations in the File, defaulting to
	// ConveyNow for each top level declaration.
	//
	// We then check to see if the decl is a TestXXX function, and if so, look to
	// see if it calls t.Parallel(). If it does, use "Convey", otherwise use
	// "ConveyNow".
	for _, decl := range f.Decls {
		conveyKind := "Run"
		if fn := isTestFunction(decl); fn != nil {
			if hasTParallel(fset, fn.Body) {
				conveyKind = "Parallel"
			}
		}

		// This is a hack for keeping track of code like:
		//
		//    Convey("name", func(c C) {
		//       ...
		//    })
		//
		// In order to keep track of `c`. We want to replace this with `t`, but we
		// need to be able to find `c.So` and `c.SoMsg` calls. Note that this is
		// only set on the way down the stack, meaning if there are nested conveys
		// with different names for C, this would be wrong... but we also expect
		// that to be very rare/non-existant.
		//
		// If this is ".", it means that the original convey suite was using the
		// implicit context (which is 99% of cases).
		oldConveyContextName := "."

		ast.Inspect(decl, func(c ast.Node) bool {
			if convCall, _ := isConveyCall(c, []string{conveyImportName, oldConveyContextName}, "Convey"); convCall != nil {
				if len(convCall.Args) == 3 {
					convCall.Fun = &ast.SelectorExpr{
						X:   &ast.Ident{NamePos: convCall.Pos(), Name: "ftt"},
						Sel: &ast.Ident{Name: conveyKind},
					}
				} else {
					convCall.Fun = &ast.SelectorExpr{
						X:   &ast.Ident{NamePos: convCall.Pos(), Name: "t"},
						Sel: &ast.Ident{Name: conveyKind},
					}
				}

				lastArg := convCall.Args[len(convCall.Args)-1]

				if cbArg, ok := lastArg.(*ast.FuncLit); ok {
					oldConveyContextName = "."
					if len(cbArg.Type.Params.List) == 1 {
						if names := cbArg.Type.Params.List[0].Names; len(names) == 1 {
							oldConveyContextName = names[0].Name
						}
					}
					cbArg.Type.Params.List = []*ast.Field{
						{
							Names: []*ast.Ident{{Name: "t"}},
							Type: &ast.StarExpr{
								X: &ast.SelectorExpr{
									X:   &ast.Ident{Name: "ftt"},
									Sel: &ast.Ident{Name: "Test"},
								},
							},
						},
					}
				} else if id, ok := lastArg.(*ast.Ident); ok && id.Name == "nil" {
					// artifacts from convey composer in webbrowser... there are some
					// tests which still have `nil` in them.
					//
					// ignore
				} else {
					pos := fset.Position(lastArg.Pos())
					pos.Column += 1 // Column is 0-based, (most) editors are 1-based
					// We are on the same line as the Convey, so adjust the column a bit.
					if pos.Line == fset.Position(convCall.Pos()).Line {
						if conveyImportName == "." {
							// we added "ftt." to the beginning of `Convey`
							pos.Column += len("ftt.")
						} else {
							// we replaced conveyImportName with "ftt"
							pos.Column -= len(conveyImportName)
							pos.Column += len("ftt")
						}
					}
					log.Println("WARN: Could not convert convey suite callback function at", pos)
					warned = true
				}
				return true
			}

			if soCall, _ := isConveyCall(c, []string{"c", oldConveyContextName}, "So"); soCall != nil {
				// So(arg0, shouldSomething, argRest)
				// oldConveyContextName.So(arg0, conveyImportName.ShouldSomething, argRest)
				pkg := convey
				comparisonID := selectorOrIdent(soCall.Args[1], conveyImportName)
				remapper := assertionMap[assertionKey{pkg, comparisonID.Name}]
				if remapper == nil {
					pkg = assertions
					comparisonID = selectorOrIdent(soCall.Args[1], assertionsImportName)
					remapper = assertionMap[assertionKey{pkg, comparisonID.Name}]
				}
				origArg1 := soCall.Args[1]
				adapted, err := remapper.handle(soCall, conveyImportName)
				if adapted {
					buf := strings.Builder{}
					if err := printer.Fprint(&buf, fset, origArg1); err != nil {
						panic(err)
					}
					adaptedRepr := buf.String()
					if adaptedAssertions.Add(adaptedRepr) {
						log.Printf("WARN: Adapting %s (first instance %s)", adaptedRepr, fset.Position(origArg1.Pos()))
						warned = true
					}
					if adaptedAssertions.Has(comparisonID.Name) {
						needAssertions = true
					}
				}
				if err != nil {
					log.Printf("WARN: unable to handle So: %s: %s\n", err, fset.Position(c.Pos()))
					warned = true
				}
				return false
			}

			if soMsgCall, _ := isConveyCall(c, []string{"c", oldConveyContextName}, "SoMsg"); soMsgCall != nil {
				// there are so few of these we'll do them by hand, so just print it out
				// here:
				log.Println("WARN: found SoMsg at (needs manual fix `if Check(...) { t.Fatal(msg) }`)", fset.Position(c.Pos()))
				warned = true
				return false
			}

			return true
		})

	}

	astutil.DeleteNamedImport(fset, f, conveyImportName, convey)
	astutil.DeleteImport(fset, f, convey)
	if !needAssertions {
		astutil.DeleteNamedImport(fset, f, conveyImportName, assertions)
		astutil.DeleteImport(fset, f, assertions)
	}
	astutil.AddImport(fset, f, ftt)
	astutil.AddImport(fset, f, should)
	if adaptedAssertions.Len() > 0 {
		astutil.AddImport(fset, f, adapt)
	}
	astutil.AddImport(fset, f, assert)

	return
}

func main() {
	var dryrun = flag.Bool("dry", false, "if set, only does a dry run")
	var stopwarn = flag.Bool("x", false, "if set, stop on first warning")
	flag.Parse()

	eachFile(func(fset *token.FileSet, file *ast.File) bool {
		warn := rewrite(fset, file)
		if !*dryrun {
			fname := fset.Position(file.FileStart).Filename
			ofile, err := os.Create(fname)
			if err != nil {
				log.Fatal(err)
			}
			defer ofile.Close()
			if err := format.Node(ofile, fset, file); err != nil {
				log.Fatal(err)
			}
			if *stopwarn && warn {
				log.Println("stopping on first warning")
				return false
			}
		}
		return true
	})
}
