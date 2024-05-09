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

package protoutil

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"
	"github.com/google/cel-go/common/types/traits"
	"google.golang.org/protobuf/proto"

	"go.chromium.org/luci/common/errors"

	pb "go.chromium.org/luci/buildbucket/proto"
)

// BuildCelEnv is a cel environment with Build proto as its variable.
type BuildCelEnv struct {
	env *cel.Env
}

func fullName(msg proto.Message) string {
	return string(msg.ProtoReflect().Descriptor().FullName())
}

// NewBuildCelEnv creates a cel environment to work with Build proto.
func NewBuildCelEnv() (*BuildCelEnv, error) {
	bldMsg := &pb.Build{}
	spM := &pb.StringPair{}
	env, err := cel.NewEnv(
		cel.Types(bldMsg, spM),
		cel.Variable("build", cel.ObjectType(fullName(bldMsg))),
		cel.Function(
			"has_key",
			cel.MemberOverload(
				"string_pairs_has_key",
				[]*cel.Type{
					cel.ListType(cel.ObjectType(fullName(spM))),
					cel.StringType,
				},
				cel.BoolType,
				cel.BinaryBinding(stringPairsHasKey),
			),
		),
		cel.Function(
			"get_value",
			cel.MemberOverload(
				"string_pairs_get_value",
				[]*cel.Type{
					cel.ListType(cel.ObjectType(fullName(spM))),
					cel.StringType,
				},
				cel.StringType,
				cel.BinaryBinding(stringPairsGetValue),
			),
		),
	)
	if err != nil {
		return nil, err
	}
	return &BuildCelEnv{env: env}, nil
}

// Compile parses and checks the expression `expr` against the cel type in build
// cel environment for validation.
// If succeed, it will return the compiled cel.Ast (Abstract Syntax Tree) for
// future use.
func (bce *BuildCelEnv) Compile(expr string, celType *cel.Type) (*cel.Ast, error) {
	ast, iss := bce.env.Compile(expr)
	if iss.Err() != nil {
		return ast, errors.Reason("faield to compile %s", iss.Err()).Err()
	}
	if !reflect.DeepEqual(ast.OutputType(), celType) {
		return ast, errors.Reason("expect %v, got %v", celType, ast.OutputType()).Err()
	}
	return ast, nil
}

// Program generates an evaluable instance of the Ast within BuildCelEnv.
func (bce *BuildCelEnv) Program(ast *cel.Ast) (cel.Program, error) {
	return bce.env.Program(ast)
}

type baseBuildCel struct {
	env *BuildCelEnv
	prg cel.Program
}

func newBaseBuildCel(expr string, celType *cel.Type) (*baseBuildCel, error) {
	bc := &baseBuildCel{}
	var err error
	if bc.env, err = NewBuildCelEnv(); err != nil {
		return nil, errors.Annotate(err, "create cel environment").Err()
	}

	// Compile
	var ast *cel.Ast
	ast, err = bc.env.Compile(expr, celType)
	if err != nil {
		return nil, errors.Annotate(err, "error compiling expression %q", expr).Err()
	}

	// Program
	bc.prg, err = bc.env.Program(ast)
	if err != nil {
		return nil, errors.Annotate(err, "program error").Err()
	}
	return bc, nil
}

func (bc *baseBuildCel) Eval(b *pb.Build) (ref.Val, *cel.EvalDetails, error) {
	return bc.prg.Eval(map[string]any{
		"build": b,
	})
}

// BoolBuildCel is a cel program to evaluate a Build message against a list of
// bool expressions.
type BoolBuildCel struct {
	base *baseBuildCel
}

// NewBoolBuildCel generates a cel program to evaluate a Build message against a
// list of bool expressions (aka `predicates`).
// The predicates are concatenated with "&&", meaning that the Build needs to
// match all predicates to pass `Eval`.
func NewBoolBuildCel(predicates []string) (*BoolBuildCel, error) {
	expr := strings.Join(predicates, " && ")
	base, err := newBaseBuildCel(expr, cel.BoolType)
	if err != nil {
		return nil, err
	}
	return &BoolBuildCel{base: base}, nil
}

// Eval evaluates the given build.
// If the build matchs all predicates, Eval returns true; Otherwise false.
func (bbs *BoolBuildCel) Eval(b *pb.Build) (bool, error) {
	out, _, err := bbs.base.Eval(b)
	if err != nil {
		return false, err
	}
	return out.Value().(bool), nil
}

// StringMapBuildCel is a cel program to return the requested information of
// a Build message in a string map.
type StringMapBuildCel struct {
	base *baseBuildCel
}

// getExpression converts a string map to a string so it can be used as an
// cel expression.
func getExpression(strMap map[string]string) string {
	if len(strMap) == 0 {
		return ""
	}
	expr := `{`
	remaining := len(strMap)
	for k, v := range strMap {
		remaining -= 1
		expr += fmt.Sprintf("%q:%s", k, v)
		if remaining > 0 {
			expr += ","
		}
	}
	expr += `}`
	return expr
}

// NewStringMapBuildCel generates a cel program to evaluate a Build message
// against a string map. The values of the map can be either a cel expression
// for the build which should output a string, like `build.summary_markdown`, or
// a string literal like `"random string literal"`.
func NewStringMapBuildCel(strMap map[string]string) (*StringMapBuildCel, error) {
	base, err := newBaseBuildCel(getExpression(strMap), cel.MapType(cel.StringType, cel.StringType))
	if err != nil {
		return nil, err
	}
	return &StringMapBuildCel{base: base}, nil
}

// Eval evaluates the build and returns the evaluation result.
func (smbs *StringMapBuildCel) Eval(b *pb.Build) (map[string]string, error) {
	out, _, err := smbs.base.Eval(b)
	if err != nil {
		return nil, err
	}

	outVal, err := out.ConvertToNative(reflect.TypeOf(map[string]string{}))
	if err != nil {
		return nil, err
	}

	return outVal.(map[string]string), nil
}

// stringPairsHasKey implements the custom function
// `build.tags.has_key("key") bool`.
func stringPairsHasKey(strPairsVal ref.Val, keyVal ref.Val) ref.Val {
	sPirs := strPairsVal.(traits.Lister)
	key := string(keyVal.(types.String))
	for it := sPirs.Iterator(); it.HasNext() == types.True; {
		sp := it.Next().Value().(*pb.StringPair)
		if sp.Key == key {
			return types.True
		}
	}
	return types.False
}

// stringPairsGetValue implements the custom function
// `build.tags.get_value("key") string`.
func stringPairsGetValue(strPairsVal ref.Val, keyVal ref.Val) ref.Val {
	sPirs := strPairsVal.(traits.Lister)
	key := string(keyVal.(types.String))
	for it := sPirs.Iterator(); it.HasNext() == types.True; {
		sp := it.Next().Value().(*pb.StringPair)
		if sp.Key == key {
			return types.String(sp.Value)
		}
	}
	return types.String("")
}
