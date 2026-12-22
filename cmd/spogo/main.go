package main

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"github.com/alecthomas/kong"
	"github.com/steipete/spogo/internal/app"
	"github.com/steipete/spogo/internal/cli"
)

var exitFunc = os.Exit

func main() {
	exitFunc(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out io.Writer, errOut io.Writer) int {
	command := cli.New()
	exitCode := -1
	parser, err := kong.New(
		command,
		kong.Name("spogo"),
		kong.TypeMapper(reflect.TypeFor[string](), kong.MapperFunc(nonBlankString)),
		kong.Description("Spotify power CLI using browser cookies or official OAuth."),
		kong.UsageOnError(),
		kong.Writers(out, errOut),
		kong.Vars(cli.VersionVars()),
		kong.Exit(func(code int) {
			exitCode = code
		}),
	)
	if err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 2
	}
	cli.RegisterCompletion(parser)
	if exitCode >= 0 {
		return exitCode
	}
	kctx, err := parser.Parse(args)
	if exitCode >= 0 {
		return exitCode
	}
	if err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 2
	}
	if command.Completion.Shell != "" {
		if err := cli.WriteCompletion(kctx, command.Completion.Shell); err != nil {
			_, _ = fmt.Fprintln(errOut, err)
			return 2
		}
		return 0
	}
	settings, err := command.Globals.Settings()
	if err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 2
	}
	ctx, err := app.NewContext(settings)
	if err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 1
	}
	ctx.Output.Out = out
	ctx.Output.Err = errOut
	if err := ctx.ValidateProfile(); err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return 2
	}
	if err := kctx.Run(ctx); err != nil {
		ctx.Output.Errorf("%v", err)
		return app.ExitCode(err)
	}
	return 0
}

// Omitted options can select a default profile or device. An explicit blank
// must fail before configuration or any command side effects.
func nonBlankString(ctx *kong.DecodeContext, target reflect.Value) error {
	var value string
	if err := ctx.Scan.PopValueInto("string", &value); err != nil {
		return err
	}
	// Kong parses flags first, then decodes environment defaults into the
	// field itself. Only an already set flag can supersede a blank default.
	overriddenDefault := target == ctx.Value.Target && ctx.Value.Set
	if !overriddenDefault && strings.TrimSpace(value) == "" {
		return fmt.Errorf("value must not be blank")
	}
	target.SetString(value)
	return nil
}
