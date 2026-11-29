package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

func readRelease(input io.Reader) (release, io.Reader, error) {
	reader := bufio.NewReaderSize(input, 257)
	line, err := reader.ReadSlice('\n')
	if err != nil || len(line) > 256 {
		return release{}, nil, fmt.Errorf("read deployment header: invalid or oversized header")
	}
	fields := strings.Fields(string(line))
	if len(fields) != 4 || fields[0] != "cloudkey-lcd-v1" {
		return release{}, nil, fmt.Errorf("invalid deployment header")
	}
	build, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil || build == 0 {
		return release{}, nil, fmt.Errorf("invalid build number")
	}
	size, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || size <= 0 || size > maxBinary {
		return release{}, nil, fmt.Errorf("invalid binary size")
	}
	digest, err := hex.DecodeString(fields[3])
	if err != nil || len(digest) != sha256.Size || strings.ToLower(fields[3]) != fields[3] {
		return release{}, nil, fmt.Errorf("invalid SHA-256 digest")
	}
	return release{Build: build, Size: size, SHA256: fields[3]}, reader, nil
}

func writeReleaseFile(dir string, input io.Reader, want release) (string, error) {
	file, err := os.CreateTemp(dir, ".cloudkey-lcd-new-")
	if err != nil {
		return "", fmt.Errorf("create binary staging file: %w", err)
	}
	path := file.Name()
	defer file.Close()
	hash := sha256.New()
	written, err := io.CopyN(io.MultiWriter(file, hash), input, want.Size)
	if err != nil {
		os.Remove(path)
		return "", fmt.Errorf("read binary payload after %d bytes: %w", written, err)
	}
	if written != want.Size {
		os.Remove(path)
		return "", fmt.Errorf("binary payload has %d bytes, expected %d", written, want.Size)
	}
	if extra, err := io.CopyN(io.Discard, input, 1); err == nil && extra != 0 {
		os.Remove(path)
		return "", fmt.Errorf("binary payload exceeds declared size")
	} else if err != nil && err != io.EOF {
		os.Remove(path)
		return "", fmt.Errorf("check binary payload end: %w", err)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want.SHA256 {
		os.Remove(path)
		return "", fmt.Errorf("binary SHA-256 mismatch")
	}
	if err := file.Chmod(0755); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("set binary permissions: %w", err)
	}
	if err := file.Sync(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("sync binary: %w", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("close binary staging file: %w", err)
	}
	return path, nil
}
