package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime/debug"

	"jmanage/internal/ui"
)

// version is set by release builds through -ldflags.
var version string

const usageText = `Usage: jmanage <command> [arguments]

Commands:
  available  List available JDKs; Enter installs the highlighted JDK
  installed  List installed JDKs; Enter selects and Del uninstalls
  doctor     Check whether shims are in PATH and JAVA_HOME is set
  env        Print a snippet to add jmanage shims to your PATH

Flags:
  --help     Show this help
  --version  Print the jmanage version
`

// App contains the CLI's input and output streams.
type App struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Run executes the CLI and returns a process exit code.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	a := App{Stdin: stdin, Stdout: stdout, Stderr: stderr}
	return a.Run(ctx, args)
}

// Run executes the CLI with the configured streams.
func (a *App) Run(ctx context.Context, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(a.Stdout, usageText)
		return 0
	}
	if args[0] == "--version" {
		fmt.Fprintf(a.Stdout, "jmanage %s\n", currentVersion())
		return 0
	}

	command := args[0]
	commandArgs := args[1:]
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(a.Stderr)
	fs.Usage = func() { fmt.Fprint(a.Stderr, usageText) }
	if err := fs.Parse(commandArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	var err error
	switch command {
	case "available":
		err = a.runAvailable(ctx, fs.Args())
	case "installed":
		err = a.runInstalled(ctx, fs.Args())
	case "doctor":
		err = a.runDoctor(ctx, fs.Args())
	case "env":
		err = a.runEnv(fs.Args())
	default:
		fmt.Fprintf(a.Stderr, "jmanage: unknown command %q\n", command)
		fmt.Fprint(a.Stderr, usageText)
		return 2
	}
	if err != nil {
		fmt.Fprintf(a.Stderr, "jmanage: %v\n", err)
		return 1
	}
	return 0
}

func currentVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

// runTask keeps plain status text off stdout so piped output stays parseable.
func (a *App) runTask(ctx context.Context, interactive bool, title string, operation ui.Operation) error {
	output := a.Stdout
	if !interactive {
		output = a.Stderr
	}
	return ui.RunTask(ctx, a.Stdin, output, interactive, title, operation)
}

func (a *App) printWarning(warning string) {
	if warning != "" {
		fmt.Fprintf(a.Stderr, "jmanage: warning: %s\n", warning)
	}
}
