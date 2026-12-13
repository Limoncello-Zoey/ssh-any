package portablecontrol

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
)

func lockSession(f *os.File) error {
	var start windows.Overlapped
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &start)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errSessionBusy
	}
	return err
}
