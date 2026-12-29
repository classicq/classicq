//go:build windows

package sys

import "os"

// Writable reports whether path lacks the read-only attribute. os.Stat
// shows that attribute as cleared write bits.
func Writable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&0200 != 0
}
