//go:build !darwin && !linux

package shim

import (
	"os"
	"os/exec"
)

func execProcess(executable string, args []string, environment []string) error {
	command := exec.Command(executable, args[1:]...)
	command.Args = args
	command.Env = environment
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	return command.Run()
}
