package operator

import (
	"fmt"
	"os"
	"syscall"
)

func makePrivateDir(path string) error { return os.Mkdir(path, 0700) }

func checkPrivate(path string, directory bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if (directory && !info.IsDir()) || (!directory && !info.Mode().IsRegular()) ||
		info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("not owned by the current user with private permissions: %s", path)
	}
	return nil
}
