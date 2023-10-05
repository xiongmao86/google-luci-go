// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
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
	"io/ioutil"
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
const should = "go.chromium.org/luci/common/testing/assert/should"
const assert = "go.chromium.org/luci/common/testing/assert"
const adapt = "go.chromium.org/luci/common/testing/assert/assertimpl/adapt"
const assertions = "go.chromium.org/luci/common/testing/assertions"

// this is a set of adapted comparisons from the `assertions` library; if we
// encounter none of these while processing a file, we will attempt to remove
// `assertions` from the imports.
//
// Notably; the ShouldResembleProto family is all just should.Resemble now.
var adaptedAssertions = stringset.NewFromSlice(
	"ShouldBeBetweenOrEqual",
	"ShouldBeBlank",
	"ShouldBeGreaterThan",
	"ShouldBeIn",
	"ShouldBeLessThan",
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
	"ShouldBeZero",
	"ShouldContainErr",
	"ShouldContainKey",
	"ShouldHaveAppStatus",
	"ShouldHaveGRPCStatus",
	"ShouldHaveRPCCode",
	"ShouldHaveSameTypeAs",
	"ShouldNotContainKey",
	"ShouldNotResemble",
	"ShouldResembleProtoJSON",
	"ShouldResembleProtoText",
)

type mappedComp struct {
	name    string
	hasArgs bool
	special func(name string, extraArgs []ast.Expr) (newName string, hasArgs bool, newExtraArgs []ast.Expr)
}

func (m *mappedComp) handle(soCall *ast.CallExpr, conveyImportName string) (adapted bool, err error) {
	comparisonID := selectorOrIdent(soCall.Args[1], conveyImportName)
	isMapped := m != nil

	// Assert(actual, ShouldSomething, original, expected, ...)
	// extraArgs contains "original, expected, ..."
	extraArgs := soCall.Args[2:]

	if isMapped && !m.hasArgs && len(extraArgs) > 0 {
		return false, fmt.Errorf("unmappable comparison args (%q, %q)", comparisonID.Name, extraArgs)
	}

	// So( -> Assert(
	soCall.Fun = &ast.Ident{Name: "Assert"}

	// Assert(actual, should.Whatever, original, expected, ...) ->
	// Assert(actual, should.Whatever)
	soCall.Args = soCall.Args[:2]

	if !isMapped {
		// Assert(actual, ShouldCustom) ->
		// Assert(actual, adapt.Convey(ShouldCustom)(original, expected, ...))
		soCall.Args[1] = &ast.CallExpr{
			Fun: &ast.CallExpr{
				Fun: &ast.SelectorExpr{
					X:   &ast.Ident{Name: "adapt"},
					Sel: &ast.Ident{Name: "Convey"},
				},
				Args: []ast.Expr{soCall.Args[1]},
			},
			Args: extraArgs,
		}
	} else {
		name := m.name
		hasArgs := m.hasArgs
		if m.special != nil {
			name, hasArgs, extraArgs = m.special(name, extraArgs)
		}
		if hasArgs {
			// Assert(actual, ShouldCustom) ->
			// Assert(actual, should.Mapped(original, expected, ...))
			soCall.Args[1] = &ast.CallExpr{
				Fun: &ast.SelectorExpr{
					X:   &ast.Ident{Name: "should"},
					Sel: &ast.Ident{Name: name},
				},
				Args: extraArgs,
			}
		} else {
			// NOTE: This case with multiple expected args already returned an error up
			// top.
			// Assert(actual, ShouldThing) ->
			// Assert(actual, should.Mapped)
			soCall.Args[1] = &ast.SelectorExpr{
				X:   &ast.Ident{Name: "should"},
				Sel: &ast.Ident{Name: name},
			}
		}
	}

	// Assert(actual, ... -> Assert(t, actual, ...
	soCall.Args = append([]ast.Expr{&ast.Ident{Name: "t"}}, soCall.Args...)

	return !isMapped, nil
}

type assertionKey struct {
	pkg  string
	name string
}

var assertionMap = map[assertionKey]*mappedComp{
	{convey, "ShouldAlmostEqual"}:      {"AlmostEqual", true, nil},
	{convey, "ShouldBeBetween"}:        {"BeBetween", true, nil},
	{convey, "ShouldBeBetweenOrEqual"}: {"ShouldBeBetweenOrEqual", true, nil},
	{convey, "ShouldBeEmpty"}:          {"BeEmpty", false, nil},
	{convey, "ShouldNotBeEmpty"}:       {"NotBeEmpty", false, nil},
	{convey, "ShouldBeFalse"}:          {"BeFalse", false, nil},
	{convey, "ShouldBeNil"}:            {"BeNil", false, nil},
	{convey, "ShouldBeTrue"}:           {"BeTrue", false, nil},
	{convey, "ShouldContain"}:          {"Contain", true, nil},
	{convey, "ShouldContainSubstring"}: {"ContainSubstring", true, nil},
	{convey, "ShouldEqual"}: {
		name:    "Equal",
		hasArgs: true,
		special: func(name string, extraArgs []ast.Expr) (newName string, hasArgs bool, newExtraArgs []ast.Expr) {
			if len(extraArgs) == 1 {
				arg := extraArgs[0]
				if ident, ok := arg.(*ast.Ident); ok && ident.Name == "nil" {
					// should.Equal(nil) does not work because it requires a type argument,
					// switch this to
					return "BeNil", false, nil
				}
				if lit, ok := arg.(*ast.BasicLit); ok {
					if lit.Kind == token.INT && lit.Value == "0" {
						return "BeZero", false, nil
					}
					if lit.Kind == token.STRING && len(lit.Value) == 2 {
						// covers "" and ``
						return "BeEmpty", false, nil
					}
					return "Resemble", true, extraArgs
				}
			}
			return name, true, extraArgs
		}},
	{convey, "ShouldHaveLength"}:    {"HaveLength", true, nil},
	{convey, "ShouldNotBeNil"}:      {"NotBeNil", false, nil},
	{convey, "ShouldNotEqual"}:      {"NotEqual", true, nil},
	{convey, "ShouldResemble"}:      {"Resemble", true, nil},
	{convey, "ShouldResembleProto"}: {"Resemble", true, nil},

	{assertions, "ShouldErrLike"}:   {"ErrLike", true, nil},
	{assertions, "ShouldPanicLike"}: {"PanicLike", true, nil},
	{assertions, "ShouldUnwrapTo"}:  {"ErrLike", true, nil},
}

func eachFile(cb func(fset *token.FileSet, fil *ast.File)) {
	for _, fname := range flag.Args() {
		fset := token.NewFileSet()

		dat, err := ioutil.ReadFile(fname)
		if err != nil {
			log.Fatal(err)
		}

		fil, err := parser.ParseFile(fset, fname, dat, parser.ParseComments)
		if err != nil {
			log.Fatal(err)
		}

		if astutil.UsesImport(fil, convey) {
			log.Println("REWRITE", fname)
			cb(fset, fil)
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

func rewrite(fset *token.FileSet, f *ast.File) {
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
					}
					if adaptedAssertions.Has(comparisonID.Name) {
						needAssertions = true
					}
				}
				if err != nil {
					log.Printf("WARN: unable to handle So: %s: %s\n", err, fset.Position(c.Pos()))
				}
				return false
			}

			if soMsgCall, _ := isConveyCall(c, []string{"c", oldConveyContextName}, "SoMsg"); soMsgCall != nil {
				// there are so few of these we'll do them by hand, so just print it out
				// here:
				log.Println("WARN: found SoMsg at (needs manual fix `if Check(...) { t.Fatal(msg) }`)", fset.Position(c.Pos()))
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
	astutil.AddNamedImport(fset, f, ".", assert)
}

func main() {
	var dryrun = flag.Bool("dry", false, "if set, only does a dry run")
	flag.Parse()

	eachFile(func(fset *token.FileSet, file *ast.File) {
		rewrite(fset, file)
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
		}
	})
}
