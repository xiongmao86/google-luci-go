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
// go.chromium.org/luci/common/testing/bdd.
//
// This makes the following changes:
//   - Converts all Convey function calls to bdd.Convey/ConveyNow calls. If test
//     functions have `t.Parallel()` in them, this will convert to Convey calls
//     (parallel suites) and if not, this will convert to ConveyNow calls
//     (serial suites). If this cannot determine if the outer call context is
//     parallel, this defaults to ConveyNow. This also attempts to rewrite
//     the callback from `func() {...}` to `func(t *bdd.Test) {...}`. If the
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
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"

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
const bdd = "go.chromium.org/luci/common/testing/bdd"
const should = "github.com/smarty/assertions/should"

var assertions = stringset.NewFromSlice(
	"ShouldAlmostEqual",
	"ShouldBeBetween",
	"ShouldBeBetweenOrEqual",
	"ShouldBeBlank",
	"ShouldBeChronological",
	"ShouldBeEmpty",
	"ShouldBeError",
	"ShouldBeFalse",
	"ShouldBeGreaterThan",
	"ShouldBeGreaterThanOrEqualTo",
	"ShouldBeIn",
	"ShouldBeLessThan",
	"ShouldBeLessThanOrEqualTo",
	"ShouldBeNil",
	"ShouldBeTrue",
	"ShouldBeZeroValue",
	"ShouldContain",
	"ShouldContainKey",
	"ShouldContainSubstring",
	"ShouldEndWith",
	"ShouldEqual",
	"ShouldEqualJSON",
	"ShouldEqualTrimSpace",
	"ShouldEqualWithout",
	"ShouldHappenAfter",
	"ShouldHappenBefore",
	"ShouldHappenBetween",
	"ShouldHappenOnOrAfter",
	"ShouldHappenOnOrBefore",
	"ShouldHappenOnOrBetween",
	"ShouldHappenWithin",
	"ShouldHaveLength",
	"ShouldHaveSameTypeAs",
	"ShouldImplement",
	"ShouldNotAlmostEqual",
	"ShouldNotBeBetween",
	"ShouldNotBeBetweenOrEqual",
	"ShouldNotBeBlank",
	"ShouldNotBeChronological",
	"ShouldNotBeEmpty",
	"ShouldNotBeIn",
	"ShouldNotBeNil",
	"ShouldNotBeZeroValue",
	"ShouldNotContain",
	"ShouldNotContainKey",
	"ShouldNotContainSubstring",
	"ShouldNotEndWith",
	"ShouldNotEqual",
	"ShouldNotHappenOnOrBetween",
	"ShouldNotHappenWithin",
	"ShouldNotHaveSameTypeAs",
	"ShouldNotImplement",
	"ShouldNotPanic",
	"ShouldNotPanicWith",
	"ShouldNotPointTo",
	"ShouldNotResemble",
	"ShouldNotStartWith",
	"ShouldPanic",
	"ShouldPanicWith",
	"ShouldPointTo",
	"ShouldResemble",
	"ShouldStartWith",
	"ShouldWrap",
)

func eachFile(cb func(fset *token.FileSet, fil *ast.File)) {
	for _, fname := range os.Args[1:] {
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

func isConveyCall(c ast.Node, localName string, targets ...string) (*ast.CallExpr, string) {
	if exp, ok := c.(*ast.ExprStmt); ok {
		if call, ok := exp.X.(*ast.CallExpr); ok {
			for _, target := range targets {
				if localName == "." {
					if fun, ok := call.Fun.(*ast.Ident); ok && fun.Name == target {
						return call, target
					}
				} else if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == localName && sel.Sel.Name == target {
						return call, target
					}
				}
			}
		}
	}
	return nil, ""
}

func maybeConveySel(c ast.Node, localName string) *ast.Ident {
	if localName == "." {
		if ident, ok := c.(*ast.Ident); ok {
			return ident
		}
	} else if sel, ok := c.(*ast.SelectorExpr); ok {
		if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == localName {
			return sel.Sel
		}
	}
	return nil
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

func getConveyImportLocalName(fset *token.FileSet, f *ast.File) string {
	localName := "convey"
	for _, imp := range f.Imports {
		if imp.Path.Value == fmt.Sprintf(`"%s"`, convey) {
			if imp.Name != nil {
				localName = imp.Name.Name
			}
			break
		}
	}
	return localName
}

func rewrite(fset *token.FileSet, f *ast.File) {
	localName := getConveyImportLocalName(fset, f)

	// We explicitly loop through declarations in the File, defaulting to
	// ConveyNow for each top level declaration.
	//
	// We then check to see if the decl is a TestXXX function, and if so, look to
	// see if it calls t.Parallel(). If it does, use "Convey", otherwise use
	// "ConveyNow".
	for _, decl := range f.Decls {
		conveyKind := "ConveyNow"
		if fn := isTestFunction(decl); fn != nil {
			if hasTParallel(fset, fn.Body) {
				conveyKind = "Convey"
			}
		}

		ast.Inspect(decl, func(c ast.Node) bool {
			if convCall, _ := isConveyCall(c, localName, "Convey"); convCall != nil {
				if len(convCall.Args) == 3 {
					convCall.Fun = &ast.SelectorExpr{
						X:   &ast.Ident{NamePos: convCall.Pos(), Name: "bdd"},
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
					testName := "t"
					if len(cbArg.Type.Params.List) == 1 {
						if names := cbArg.Type.Params.List[0].Names; len(names) == 1 {
							testName = names[0].Name
						}
					}
					cbArg.Type.Params.List = []*ast.Field{
						{
							Names: []*ast.Ident{{Name: testName}},
							Type: &ast.StarExpr{
								X: &ast.SelectorExpr{
									X:   &ast.Ident{Name: "bdd"},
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
						if localName == "." {
							// we added "bdd." to the beginning of `Convey`
							pos.Column += len("bdd.")
						} else {
							// we replaced localName with "bdd"
							pos.Column -= len(localName)
							pos.Column += len("bdd")
						}
					}
					log.Println("WARN: Could not convert convey suite callback function at", pos)
				}
			} else if soCall, soOrSoMsg := isConveyCall(c, localName, "So", "SoMsg"); soCall != nil {
				soCall.Fun = &ast.SelectorExpr{
					X:   &ast.Ident{Name: "t"},
					Sel: &ast.Ident{Name: soOrSoMsg},
				}
				if localName == "." {
					if shouldId, ok := soCall.Args[1].(*ast.Ident); ok && assertions.Has(shouldId.Name) {
						soCall.Args[1] = &ast.SelectorExpr{
							X:   &ast.Ident{Name: "should"},
							Sel: &ast.Ident{Name: shouldId.Name[len("Should"):]},
						}
					}
				} else {
					if assertion := maybeConveySel(soCall.Args[1], localName); assertion != nil && assertions.Has(assertion.Name) {
						soCall.Args[1] = &ast.SelectorExpr{
							X:   &ast.Ident{Name: "should"},
							Sel: &ast.Ident{Name: assertion.Name[len("Should"):]},
						}
					}
				}
			}
			return true
		})

	}

	astutil.DeleteNamedImport(fset, f, localName, convey)
	astutil.DeleteImport(fset, f, convey)
	astutil.AddImport(fset, f, bdd)
	astutil.AddImport(fset, f, should)
}

func main() {
	eachFile(func(fset *token.FileSet, file *ast.File) {
		fname := fset.Position(file.FileStart).Filename
		rewrite(fset, file)
		ofile, err := os.Create(fname)
		if err != nil {
			log.Fatal(err)
		}
		defer ofile.Close()
		if err := format.Node(ofile, fset, file); err != nil {
			log.Fatal(err)
		}
	})
}
