//go:build linux || darwin

package sys

import "syscall"

func Writable(path string) bool {
	return syscall.Access(path, 2) == nil // W_OK
}
