package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"jmanage/internal/app"
	"jmanage/internal/shim"
)

func main() {
	if shim.IsTool(os.Args[0]) {
		runShim(os.Args[0], os.Args[1:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == shim.WrapperCommand {
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "jmanage shim: missing tool name")
			os.Exit(2)
		}
		runShim(os.Args[2], os.Args[3:])
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(app.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runShim(argv0 string, args []string) {
	if err := shim.Run(argv0, args); err != nil {
		if code, ok := shim.ExitCode(err); ok {
			os.Exit(code)
		}
		fmt.Fprintf(os.Stderr, "jmanage shim: %v\n", err)
		os.Exit(1)
	}
}
