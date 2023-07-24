// Copyright 2018 The LUCI Authors.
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

package swarmingimpl

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"

	"google.golang.org/api/googleapi"

	"github.com/maruel/subcommands"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/flag"
	"go.chromium.org/luci/common/flag/stringmapflag"
	"go.chromium.org/luci/common/system/signals"

	swarming "go.chromium.org/luci/swarming/proto/api_v2"
)

// CmdBots returns an object for the `bots` subcommand.
func CmdBots(authFlags AuthFlags) *subcommands.Command {
	return &subcommands.Command{
		UsageLine: "bots <options>",
		ShortDesc: "lists bots",
		LongDesc:  "List bots matching the given options.",
		CommandRun: func() subcommands.CommandRun {
			r := &botsRun{}
			r.Init(authFlags)
			return r
		},
	}
}

type botsRun struct {
	commonFlags
	outfile    string
	dimensions stringmapflag.Value
	fields     []googleapi.Field
	count      bool
}

func (b *botsRun) Init(authFlags AuthFlags) {
	b.commonFlags.Init(authFlags)
	b.Flags.StringVar(&b.outfile, "json", "", "Path to output JSON results. Implies quiet.")
	b.Flags.Var(&b.dimensions, "dimension", "Dimension to select the right kind of bot. In the form of `key=value`")
	b.Flags.Var(flag.FieldSlice(&b.fields), "field", `Fields to include in a partial response. May be repeated.
See https://pkg.go.dev/google.golang.org/api/googleapi#Field for more explanation`)
	b.Flags.BoolVar(&b.count, "count", false, "Report the count of bots instead of listing them.")
}

func (b *botsRun) Parse() error {
	if err := b.commonFlags.Parse(); err != nil {
		return err
	}
	if b.defaultFlags.Quiet && b.outfile == "" {
		return errors.Reason("specify -json when using -quiet").Err()
	}
	if b.outfile != "" {
		b.defaultFlags.Quiet = true
	}
	if b.count && len(b.fields) > 0 {
		return errors.Reason("-field cannot be used with -count").Err()
	}
	return nil
}

func indent(text []byte, spaces int) []byte {
	lines := bytes.Split(text, []byte("\n"))
	spacing := make([]byte, spaces, spaces)
	for i := 0; i < spaces; i++ {
		spacing[i] = ' '
	}
	var newLines bytes.Buffer
	for idx, line := range lines {
		if 0 < len(line) {
			newLines.Write(spacing)
			newLines.Write(line)
		}
		if idx < len(lines)-1 {
			newLines.WriteByte('\n')
		}
	}
	return newLines.Bytes()
}

func showBots(bots []*swarming.BotInfo) ([]byte, error) {
	var items bytes.Buffer
	items.Write([]byte("[\n"))
	for idx, bot := range bots {
		b, err := DefaultProtoMarshalOpts.Marshal(bot)
		if err != nil {
			return nil, err
		}
		b = indent(b, len(DefaultProtoMarshalOpts.Indent))
		items.Write(b)
		if idx < len(bots)-1 {
			items.Write([]byte(",\n"))
		}
	}
	items.Write([]byte("\n]"))
	return items.Bytes(), nil
}

var out io.Writer = os.Stdout
var writeFile = func(filepath string, output []byte) error {
	return os.WriteFile(filepath, output, 0644)
}

func (b *botsRun) bots(ctx context.Context, service swarmingService) error {
	dims := make([]*swarming.StringPair, 0, len(b.dimensions))
	for k, v := range b.dimensions {
		dims = append(dims, &swarming.StringPair{
			Key:   k,
			Value: v,
		})
	}

	var output []byte
	if b.count {
		count, err := service.CountBots(ctx, dims)
		if err != nil {
			return err
		}
		output, err = DefaultProtoMarshalOpts.Marshal(count)
		if err != nil {
			return err
		}

	} else {
		bots, err := service.ListBots(ctx, dims)
		if err != nil {
			return err
		}
		output, err = showBots(bots)
		if err != nil {
			return err
		}
	}

	if !b.defaultFlags.Quiet {
		fmt.Fprintf(out, "%s\n", output)
	}
	if b.outfile != "" {
		output = append(output, '\n')
		if err := writeFile(b.outfile, output); err != nil {
			return err
		}
	}
	return nil
}

func (b *botsRun) main(_ subcommands.Application) error {
	ctx, cancel := context.WithCancel(b.defaultFlags.MakeLoggingContext(os.Stderr))
	defer cancel()
	defer signals.HandleInterrupt(cancel)()
	service, err := b.createSwarmingClient(ctx)
	if err != nil {
		return err
	}
	return b.bots(ctx, service)
}

func (b *botsRun) Run(a subcommands.Application, args []string, _ subcommands.Env) int {
	if len(args) != 0 {
		fmt.Fprintf(a.GetErr(), "%s: unknown args: %s\n", a.GetName(), args)
		return 1
	}
	if err := b.Parse(); err != nil {
		fmt.Fprintf(a.GetErr(), "%s: %s\n", a.GetName(), err)
		return 1
	}
	if err := b.main(a); err != nil {
		fmt.Fprintf(a.GetErr(), "%s: %s\n", a.GetName(), err)
		return 1
	}
	return 0
}
