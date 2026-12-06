//go:build linux || darwin

package sys

import "syscall"

func Sys_IO_Path_Writable(path string) bool {
	return syscall.Access(path, 2) == nil // W_OK
}
