package transfer

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

const stagingDir = ".sshany-staging-v1"
const lockName = "lease.lock"

type Storage struct {
	root, stage *os.Root
	lock        *os.File
	recovered   int
}

func OpenStorage(dir string) (*Storage, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	s := &Storage{root: root}
	if err := s.prepare(); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Storage) Recovered() int { return s.recovered }

func (s *Storage) Close() error {
	var errs []error
	if s.stage != nil {
		errs = append(errs, s.stage.Close())
	}
	if s.root != nil {
		errs = append(errs, s.root.Close())
	}
	if s.lock != nil {
		errs = append(errs, s.lock.Close())
	}
	return errors.Join(errs...)
}

func (s *Storage) prepare() error {
	if err := s.root.Mkdir(stagingDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := s.root.Lstat(stagingDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("receive staging path must be a real directory")
	}
	s.stage, err = s.root.OpenRoot(stagingDir)
	if err != nil {
		return err
	}
	lockInfo, err := s.stage.Lstat(lockName)
	if err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && !lockInfo.Mode().IsRegular() {
		return fmt.Errorf("invalid receive directory lease")
	}
	s.lock, err = s.stage.OpenFile(lockName, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := lockExclusive(s.lock); err != nil {
		return fmt.Errorf("cannot acquire receive directory lease: %w", err)
	}
	entries, err := fs.ReadDir(s.stage.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		suffix, matches := strings.CutPrefix(entry.Name(), stagingPrefix)
		if !matches || len(suffix) != 32 || strings.ToLower(suffix) != suffix || !entry.Type().IsRegular() {
			continue
		}
		if _, err := hex.DecodeString(suffix); err != nil {
			continue
		}
		if err := s.stage.Remove(entry.Name()); err != nil {
			return fmt.Errorf("cannot remove interrupted staging file: %w", err)
		}
		s.recovered++
	}
	return nil
}
