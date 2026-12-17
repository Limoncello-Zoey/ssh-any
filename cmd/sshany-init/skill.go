package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Keep the installed skill independent of both the extracted kit and the USB.
func installSkill(root, home string, windows bool) (string, error) {
	base := os.Getenv("CODEX_HOME")
	if base == "" {
		base = filepath.Join(home, ".codex")
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("CODEX_HOME must be an absolute path")
	}
	dst := filepath.Join(base, "skills", "ssh-any")
	platform := "Linux-x64"
	if windows || runtime.GOOS == "windows" {
		platform = "Windows-x64.exe"
	} else if runtime.GOARCH == "arm64" {
		platform = "Linux-arm64"
	}
	binary := filepath.Join("controller", "sshany-connect-"+platform)
	files := []string{binary, "SKILL.md"}
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return "", err
	}
	// Reserve the name before writing. Publish SKILL.md last, so an incomplete
	// installation cannot be discovered as a working skill.
	err := os.Mkdir(dst, 0700)
	existing := errors.Is(err, os.ErrExist)
	if err != nil && !existing {
		return "", err
	}
	if existing {
		stat, err := os.Lstat(dst)
		if err != nil || !stat.IsDir() {
			return "", fmt.Errorf("invalid skill directory: %s", dst)
		}
	} else {
		if err := os.Mkdir(filepath.Join(dst, "controller"), 0700); err != nil {
			_ = os.Remove(dst)
			return "", err
		}
	}
	complete := false
	var created []string
	defer func() {
		if !existing && !complete {
			for _, p := range created {
				_ = os.Remove(p)
			}
			_ = os.Remove(filepath.Join(dst, "controller"))
			_ = os.Remove(dst)
		}
	}()
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return "", err
		}
		path := filepath.Join(dst, name)
		if existing {
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() {
				return "", fmt.Errorf("incomplete or incompatible Skill; move aside %s and retry", dst)
			}
			old, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(old, data) {
				return "", fmt.Errorf("different Skill already installed; move aside %s and retry", dst)
			}
			continue
		}
		mode := os.FileMode(0600)
		if name == binary {
			mode = 0700
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return "", err
		}
		created = append(created, path)
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			return "", err
		}
	}
	complete = true
	return dst, nil
}
