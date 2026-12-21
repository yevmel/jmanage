//go:build darwin || linux

package shim

import "syscall"

func execProcess(executable string, args []string, environment []string) error {
	return syscall.Exec(executable, args, environment)
}
