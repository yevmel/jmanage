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
		runShim()
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(app.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runShim() {
	if err := shim.Run(os.Args[0], os.Args[1:]); err != nil {
		if code, ok := shim.ExitCode(err); ok {
			os.Exit(code)
		}
		fmt.Fprintf(os.Stderr, "jmanage shim: %v\n", err)
		os.Exit(1)
	}
}
