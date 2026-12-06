package sys

import (
	"io/fs"
	"os"
	"runtime"
)

func Mkdir(path string) {
	os.Mkdir(path, 0777)
}

func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// rename() of the C runtime: on Windows it fails when the target exists
func Rename(oldpath, newpath string) error {
	if runtime.GOOS == "windows" {
		if _, err := os.Lstat(newpath); err == nil {
			return fs.ErrExist
		}
	}
	return os.Rename(oldpath, newpath)
}
