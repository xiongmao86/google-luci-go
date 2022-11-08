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

// Package luagen implements a lua code generator for proto code.
//
// This is NOT a protoc-gen plugin, because it's output format is intentionally
// quite different. Instead of generating a 1:1 proto:lua output, where you run
// the generator for all required protos, then import all the generated lua,
// instead this is intended to be used to generate a single, wholly standalone,
// lua file which includes all serialization logic for a set of specific,
// provided proto messages, and internally containing codecs for included proto
// files (i.e. if you import some other proto file and embed it as a field, the
// generated lua will have an unexported table for that other proto's messages).
//
// Use it by adding a file e.g. `luagen.go` which looks like:
//
//		//go:build luagen
//
//		package main
//
//		import (
//			yours "your/package/with/protos"
//			"go.chromium.org/luci/common/proto/msgpackpb/luagen"
//	   "google.golang.org/protobuf/proto"
//		)
//
//		func main() {
//			luagen.Main(
//				&yours.YourMessage{},
//			  yours.ENUM_TYPE(0),
//			)
//		}
//
// You can then generate code for it in a go:generate comment like:
//
//	//go:generate go run luagen.go output.lua
//
// Note that the `//go:build luagen` directive in the file allows it to exist as
// a `packge main` in the same directory as other .go files. You can of course
// opt to instead put the generator snippet in a different directory, if you
// choose.
package luagen

import (
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/iotools"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const luaMaxInt = 2<<52 - 1
const luaMinInt = -2 << 52

// Main will parse the program args for a write a single output lua module path,
// and generate its contents, then exit.
//
// This function accepts a list of proto.Message instances as well as proto
// typed Enum values (i.e. which conform to the protoreflect.Enum interface).
// Order of these arguments does not matter.
//
// # Generated File Contents
//
// A non-exported `M` table, which maps from the proto message FullName
// to the codec table. So "google.protobuf.spam.Spam.Subspam" => codec table.
//
// An exported `E` table, which contains tables for supplied enums. The tables
// encode both value-to-name and name-to-value. The tables look like:
//
//	{
//	  ["full.Path.To.Enum"] = {
//	    ["ENUM_VALUE_NAME"] = 10,
//	    [10] = "ENUM_VALUE_NAME",
//	  }
//	}
//
// An exported `unmarshal(codec, string) => object` function. The returned
// `object` is a table with keys corresponding to the protobuf field names.
// Fields which were absent from the encoded string will be populated with the
// proto3 default (zero) value. This object also contains an `$marshal` method,
// and may also contain unknown fields in the `$unknown` field.
//
// An exported `marshal(object) => string` function. The returned string is
// a msgpack value suitable for passing to `unmarshal`. The generated lua code
// does NOT support deterministic encoding (because it relies on cmsgpack for
// performance reasons, which doesn't support this).
//
// # Codec tables
//
// Codec tables look like the following:
//
//	{
//	  ["marshal"]   = encodeFn,
//	  ["unmarshal"] = decodeFn,
//	}
//
// Where these functions will directly embed per-field bounds checking/decoding
// for the specific message, and will refer back to M when handling
// fields which are message types.
//
// If other fields are added to the object which aren't in the codec functions,
// they are ignored. If a field covered by the codec has the wrong type (i.e.
// float value number vs. an integer field). Additionally, this implementation
// will raise an error if an integer number would overflow a field, even though
// this is TECHNICALLY allowed in the wire format. This should hopefully prevent
// silent data loss (and the remedy would be to use e.g. int64 instead of
// a narrower int type).
func Main(objects ...interface{}) {
	if len(objects) == 0 {
		log.Fatal("luagen.Main: No proto messages or enums provided.")
	}

	if len(os.Args) < 2 {
		log.Fatal("luagen.Main: Expected output file as first argument.")
	}
	outFile := os.Args[1]
	if !strings.HasSuffix(outFile, ".lua") {
		log.Fatalf("luagen.Main: Output file does not end with `.lua`: %q", outFile)
	}
	outFile, err := filepath.Abs(outFile)
	if err != nil {
		log.Fatalf("luagen.Main: failed to calculate absolute path to outfile: %s", err)
	}

	var msgs []protoreflect.MessageDescriptor
	var enums []protoreflect.EnumDescriptor

	for _, obj := range objects {
		switch x := obj.(type) {
		case proto.Message:
			msgs = append(msgs, x.ProtoReflect().Descriptor())
		case protoreflect.MessageDescriptor:
			msgs = append(msgs, x)
		case protoreflect.Enum:
			enums = append(enums, x.Descriptor())
		case protoreflect.EnumType:
			enums = append(enums, x.Descriptor())
		case protoreflect.EnumDescriptor:
			enums = append(enums, x)
		default:
			log.Fatalf("luagen.Main: unknown object type %T", obj)
		}
	}

	if err := generate(outFile, msgs, enums); err != nil {
		log.Fatal(err)
	}
}

func generate(outFile string, msgs []protoreflect.MessageDescriptor, enums []protoreflect.EnumDescriptor) error {
	allEnumsMap := map[string]protoreflect.EnumDescriptor{}

	var addEnums func(enum protoreflect.EnumDescriptor)
	addEnums = func(enum protoreflect.EnumDescriptor) {
		key := string(enum.FullName())
		if _, ok := allEnumsMap[key]; !ok {
			allEnumsMap[key] = enum
		}
	}
	for _, enum := range enums {
		addEnums(enum)
	}

	allMsgMap := map[string]protoreflect.MessageDescriptor{}

	var addMsgs func(msg protoreflect.MessageDescriptor)
	addMsgs = func(msg protoreflect.MessageDescriptor) {
		key := string(msg.FullName())
		if _, ok := allMsgMap[key]; !ok {
			allMsgMap[key] = msg
			fields := msg.Fields()
			for i := 0; i < fields.Len(); i++ {
				field := fields.Get(i)
				if field.Kind() == protoreflect.MessageKind {
					addMsgs(field.Message())
				} else if field.Kind() == protoreflect.EnumKind {
					addEnums(field.Enum())
				}
			}
		}
	}
	for _, msg := range msgs {
		addMsgs(msg)
	}

	of, err := os.Create(outFile)
	if err != nil {
		return errors.Annotate(err, "opening output file").Err()
	}
	defer of.Close()

	_, err = iotools.WriteTracker(of, func(w io.Writer) error {
		indent := ""
		p := func(fmtS string, args ...interface{}) {
			fmt.Fprintf(w, indent+fmtS, args...)
		}
		pl := func(fmtS string, args ...interface{}) {
			p(fmtS+"\n", args...)
		}
		nl := func() {
			p("\n")
		}
		suite := func(cb func(), end string) {
			indent += "  "
			cb()
			indent = indent[:len(indent)-2]
			pl(end)
		}
		curly := func(fmtS string, args ...interface{}) func(func()) {
			return func(f func()) {
				pl(fmtS+" {", args...)
				suite(f, "}")
			}
		}
		cond := func(fmtS string, args ...interface{}) func(func()) {
			return func(f func()) {
				pl("if "+fmtS+" then", args...)
				suite(f, "end")
			}
		}

		pl("local E, M = {}, {}")

		if len(enums) > 0 {
			for _, enum := range enums {
				nl()
				curly(`E[%q] =`, enum.FullName())(func() {
					vals := enum.Values()
					for i := 0; i < vals.Len(); i++ {
						val := vals.Get(i)
						pl(`[%q] = %d,`, val.Name(), val.Number())
						pl(`[%d] = %q,`, val.Number(), val.Name())
					}
				})
			}
		}

		if len(allMsgMap) > 0 {
			for fullName, desc := range allMsgMap {
				nl()
				curly(`M["%s"] =`, fullName)(func() {
					pl("marshal = function(obj)")
					suite(func() {
						pl("local acc, origval, val, T = {}, nil, nil, nil")

						fields := desc.Fields()
						for i := 0; i < fields.Len(); i++ {
							field := fields.Get(i)
							name := field.Name()
							num := field.Number()
							kind := field.Kind()

							exType := func(luaType string) {
								cond(`T ~= "%s"`, luaType)(func() { pl(`error("field %s: expected %s, but got "..T)`, name, luaType) })
							}

							nl()
							pl("val = obj[%q] -- %d: %s", name, num, kind)
							pl("origval = val")
							cond("val ~= nil")(func() {
								pl("T = type(val)")

								switch kind {
								case protoreflect.BytesKind, protoreflect.StringKind:
									exType("string")
								case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
									exType("number")
									cond(`val > %d`, math.MaxInt32)(func() { pl(`error("field %s: overflows int32")`, name) })
									cond(`val < %d`, math.MinInt32)(func() { pl(`error("field %s: underflows int32")`, name) })
								case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
									exType("number")
									cond(`val > %d`, luaMaxInt)(func() { pl(`error("field %s: overflows lua max integer")`, name) })
									cond(`val < %d`, luaMinInt)(func() { pl(`error("field %s: underflows lua min integer")`, name) })
								case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
									exType("number")
									cond(`val < 0`)(func() { pl(`error("field %s: negative")`, name) })
									cond(`val > %d`, math.MaxUint32)(func() { pl(`error("field %s: overflows max uint32")`, name) })
								case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
									exType("number")
									cond(`val < 0`)(func() { pl(`error("field %s: negative")`, name) })
									cond(`val > %d`, luaMaxInt)(func() { pl(`error("field %s: overflows lua max integer")`, name) })
								case protoreflect.FloatKind, protoreflect.DoubleKind:
									exType("number")
								case protoreflect.BoolKind:
									exType("boolean")
								case protoreflect.MessageKind:
									exType("table")
									pl(`val = val["$marshal"](val)`)
								case protoreflect.EnumKind:
									pl(`if T == "string" then`)
									suite(func() {
										pl("val = E[%q][val]", field.Enum().FullName())
										cond(`val == nil`)(func() {
											pl(`error("field %s: bad string enum value "..origval)`, name)
										})
									}, `elseif T == "number" then`)
									suite(func() {
										cond(`E[%q][val] == nil`)(func() {
											pl(`error("field %s: bad numeric enum value "..origval)`, name)
										})
									}, "else")
									suite(func() {
										pl(`error("field %s: expected number or string, but got "..T)`, name)
									}, "end")
								default:
									panic(fmt.Sprintf("unsupported field kind %s", field.Kind()))
								}

								pl("acc[%d] = val", num)
							})
						}

						nl()
						pl(`local unknown = obj["$unknown"]`)
						cond(`unknown ~= nil`)(func() {
							pl(`for k, v in pairs(unknown) do acc[k] = v end`)
						})

						pl("return cmsgpack.pack(acc)")
					}, "end,")

					nl()
					pl("unmarshal = function(msgpackpb)")
					suite(func() {
						pl("local raw = cmsgpack.unpack(msgpackpb)")
						pl("local ret = {}")

						fields := desc.Fields()
						for i := 0; i < fields.Len(); i++ {
							field := fields.Get(i)
							pl("-- %s: %d", field.Name(), field.Number())
							switch field.Kind() {
							case protoreflect.BytesKind, protoreflect.StringKind:
							case protoreflect.MessageKind:
							default:
								// panic(fmt.Sprintf("unsupported field kind %s", field.Kind()))
							}
						}

						pl("return ret")
					}, "end,")
				})
			}
		}

		nl()
		curly("return")(func() {
			pl("E = E,")
			pl("marshal = function(obj)")
			suite(func() {
				pl(`return obj["$marshal"](obj)`)
			}, "end,")
			pl("unmarshal = function(messageName, msgpackpb)")
			suite(func() {
				pl(`return M[messageName].unmarshal(msgpackpb)`)
			}, "end,")
		})

		return nil
	})

	return err
}
