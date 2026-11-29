package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func readCurrent(path string) (release, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return release{}, nil
	}
	if err != nil {
		return release{}, fmt.Errorf("stat deployment state: %w", err)
	}
	if !info.Mode().IsRegular() {
		return release{}, fmt.Errorf("deployment state is not a regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return release{}, fmt.Errorf("read deployment state: %w", err)
	}
	var current release
	if err := json.Unmarshal(data, &current); err != nil {
		return release{}, fmt.Errorf("parse deployment state: %w", err)
	}
	digest, err := hex.DecodeString(current.SHA256)
	if current.Build == 0 || current.Size <= 0 || current.Size > maxBinary || err != nil || len(digest) != 32 {
		return release{}, fmt.Errorf("invalid deployment state")
	}
	return current, nil
}

func writeCurrent(path string, current release) error {
	data, err := json.Marshal(current)
	if err != nil {
		return fmt.Errorf("marshal deployment state: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cloudkey-lcd-state-")
	if err != nil {
		return fmt.Errorf("create state staging file: %w", err)
	}
	tmpPath := tmp.Name()
	defer tmp.Close()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write deployment state: %w", err)
	}
	if err := tmp.Chmod(0600); err != nil {
		return fmt.Errorf("set state permissions: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync deployment state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close deployment state: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace deployment state: %w", err)
	}
	return syncDirectory(filepath.Dir(path))
}
