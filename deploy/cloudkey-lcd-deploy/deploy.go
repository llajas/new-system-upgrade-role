package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func deploy(ctx context.Context, input io.Reader, paths deployPaths) error {
	if err := checkDirectory(filepath.Dir(paths.binaryPath), paths.requireRootOwnership); err != nil {
		return fmt.Errorf("binary directory: %w", err)
	}
	if err := checkDirectory(paths.stateDir, paths.requireRootOwnership); err != nil {
		return fmt.Errorf("state directory: %w", err)
	}

	lock, err := os.OpenFile(filepath.Join(paths.stateDir, "deploy.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return fmt.Errorf("open deploy lock: %w", err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock deployment: %w", err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	next, reader, err := readRelease(input)
	if err != nil {
		return err
	}
	statePath := filepath.Join(paths.stateDir, "current.json")
	current, err := readCurrent(statePath)
	if err != nil {
		return err
	}
	if current.Build > next.Build {
		return fmt.Errorf("rejecting older build %d; build %d is installed", next.Build, current.Build)
	}
	if current.Build == next.Build && current.Build != 0 {
		if current.SHA256 == next.SHA256 {
			return nil
		}
		return fmt.Errorf("build %d was already deployed with a different digest", next.Build)
	}

	newFile, err := writeReleaseFile(filepath.Dir(paths.binaryPath), reader, next)
	if err != nil {
		return err
	}
	defer os.Remove(newFile)

	oldExists, err := backupCurrent(paths.binaryPath)
	if err != nil {
		return err
	}
	if err := os.Rename(newFile, paths.binaryPath); err != nil {
		return fmt.Errorf("install binary: %w", err)
	}
	if err := syncDirectory(filepath.Dir(paths.binaryPath)); err != nil {
		return rollback(ctx, paths, statePath, current, oldExists, fmt.Errorf("sync installed binary: %w", err))
	}
	if err := paths.restart(ctx); err != nil {
		return rollback(ctx, paths, statePath, current, oldExists, fmt.Errorf("restart %s: %w", serviceName, err))
	}
	if err := writeCurrent(statePath, next); err != nil {
		return rollback(ctx, paths, statePath, current, oldExists, fmt.Errorf("record deployed build: %w", err))
	}
	return nil
}

func rollback(ctx context.Context, paths deployPaths, statePath string, previous release, hadBinary bool, cause error) error {
	if hadBinary {
		if err := restoreBackup(paths.binaryPath); err != nil {
			return errors.Join(cause, fmt.Errorf("restore previous binary: %w", err))
		}
	} else if err := os.Remove(paths.binaryPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(cause, fmt.Errorf("remove failed binary: %w", err))
	}
	if err := syncDirectory(filepath.Dir(paths.binaryPath)); err != nil {
		return errors.Join(cause, fmt.Errorf("sync rollback: %w", err))
	}
	var stateErr error
	if previous.Build == 0 {
		if err := os.Remove(statePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			stateErr = fmt.Errorf("clear deployment state: %w", err)
		} else if err := syncDirectory(filepath.Dir(statePath)); err != nil {
			stateErr = fmt.Errorf("sync cleared deployment state: %w", err)
		}
	} else if err := writeCurrent(statePath, previous); err != nil {
		stateErr = fmt.Errorf("restore deployment state: %w", err)
	}
	if err := paths.restart(ctx); err != nil {
		return errors.Join(cause, stateErr, fmt.Errorf("restart previous binary: %w", err))
	}
	return errors.Join(cause, stateErr)
}
