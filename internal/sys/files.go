package sys

import (
	"io/fs"
	"os"
	"runtime"
)

// Mkdir creates the directory and ignores failures.
func Mkdir(path string) {
	os.Mkdir(path, 0777)
}

// Exists reports whether path names a file or directory.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Rename renames a file. On Windows it fails when the target exists, where
// os.Rename would replace it.
func Rename(oldpath, newpath string) error {
	if runtime.GOOS == "windows" {
		if _, err := os.Lstat(newpath); err == nil {
			return fs.ErrExist
		}
	}
	return os.Rename(oldpath, newpath)
}
