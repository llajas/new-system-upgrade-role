package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func backupCurrent(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat current binary: %w", err)
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("current binary is not a regular file")
	}
	if err := copyAtomic(path, path+".backup", ".cloudkey-lcd-backup-"); err != nil {
		return false, err
	}
	return true, nil
}

func restoreBackup(path string) error {
	return copyAtomic(path+".backup", path, ".cloudkey-lcd-restore-")
}

func copyAtomic(source, destination, prefix string) error {
	sourceInfo, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("stat %s: %w", source, err)
	}
	if !sourceInfo.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", source)
	}
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open %s: %w", source, err)
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(destination), prefix)
	if err != nil {
		return fmt.Errorf("create file beside %s: %w", destination, err)
	}
	tmp := out.Name()
	defer out.Close()
	defer os.Remove(tmp)
	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy %s: %w", source, err)
	}
	if err := out.Chmod(0755); err != nil {
		return fmt.Errorf("set executable permissions: %w", err)
	}
	if err := out.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", destination, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close %s: %w", destination, err)
	}
	if err := os.Rename(tmp, destination); err != nil {
		return fmt.Errorf("replace %s: %w", destination, err)
	}
	return syncDirectory(filepath.Dir(destination))
}

func checkDirectory(path string, requireRoot bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", path)
	}
	if requireRoot {
		owner, ok := info.Sys().(*syscall.Stat_t)
		if !ok || owner.Uid != 0 || info.Mode().Perm()&0022 != 0 {
			return fmt.Errorf("%s must be root-owned and not group/world writable", path)
		}
	}
	return nil
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open directory for sync: %w", err)
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("sync directory: %w", err)
	}
	return nil
}
