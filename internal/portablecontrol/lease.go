package portablecontrol

import (
	"errors"
	"os"
	"path/filepath"
	"sshany/internal/operator"
)

var errSessionBusy = errors.New("a session is starting or active; use status, rediscover, or disconnect")

func acquireSession(dir string) (*os.File, error) {
	if err := operator.CheckPrivateDirectory(filepath.Dir(dir)); err != nil {
		return nil, err
	}
	// Do not unlink the lock file: concurrent contenders must lock the same inode.
	path := dir + ".lock"
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = operator.CheckPrivateFile(path); err == nil {
		err = lockSession(f)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func removeSession(dir string) error {
	if err := operator.CheckPrivateDirectory(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// ClearStale removes temporary session state only if no broker owns the lease.
func ClearStale(home string) (bool, error) {
	dir := Directory(home)
	lease, err := acquireSession(dir)
	if errors.Is(err, errSessionBusy) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer lease.Close()
	if err := removeSession(dir); err != nil {
		return false, err
	}
	return true, nil
}
