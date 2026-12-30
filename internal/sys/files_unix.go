//go:build linux || darwin

package sys

import "syscall"

// Writable reports whether the process may write to path.
func Writable(path string) bool {
	return syscall.Access(path, 2) == nil // W_OK
}
