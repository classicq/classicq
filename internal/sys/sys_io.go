package sys

import (
	"os"
	"runtime"

	"io/fs"
)

func Sys_IO_Create_Directory(path string) {
	os.Mkdir(path, 0777)
}

func Sys_IO_Path_Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// rename() of the C runtime: on Windows it fails when the target exists
func Sys_rename(oldpath, newpath string) error {
	if runtime.GOOS == "windows" {
		if _, err := os.Lstat(newpath); err == nil {
			return fs.ErrExist
		}
	}
	return os.Rename(oldpath, newpath)
}
