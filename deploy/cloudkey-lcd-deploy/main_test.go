package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_deploy_installs_exact_artifact_and_retries_idempotently(t *testing.T) {
	// Given
	paths := testPaths(t, []byte("old binary"), release{})
	artifact := []byte("new binary")
	var restarts int
	paths.restart = func(context.Context) error { restarts++; return nil }
	payload := testPayload(7, artifact)

	// When
	err := deploy(context.Background(), bytes.NewReader(payload), paths)

	// Then
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	assertFile(t, paths.binaryPath, artifact)
	assertFile(t, paths.binaryPath+".backup", []byte("old binary"))
	assertCurrent(t, paths.stateDir, releaseFor(7, artifact))
	if restarts != 1 {
		t.Fatalf("restart count = %d, want 1", restarts)
	}
	if err := deploy(context.Background(), bytes.NewReader(payload), paths); err != nil {
		t.Fatalf("same build retry: %v", err)
	}
	if restarts != 1 {
		t.Fatalf("idempotent retry restarted service %d times", restarts-1)
	}
}

func Test_deploy_restores_previous_binary_after_restart_failure(t *testing.T) {
	// Given
	previous := releaseFor(3, []byte("old binary"))
	paths := testPaths(t, []byte("old binary"), previous)
	artifact := []byte("new binary")
	restarts := 0
	paths.restart = func(context.Context) error {
		restarts++
		if restarts == 1 {
			return errors.New("service failed")
		}
		return nil
	}

	// When
	err := deploy(context.Background(), bytes.NewReader(testPayload(4, artifact)), paths)

	// Then
	if err == nil || !strings.Contains(err.Error(), "service failed") {
		t.Fatalf("deploy error = %v, want restart failure", err)
	}
	assertFile(t, paths.binaryPath, []byte("old binary"))
	assertCurrent(t, paths.stateDir, previous)
	if restarts != 2 {
		t.Fatalf("restart count = %d, want failed deploy and rollback restart", restarts)
	}
}

func Test_deploy_rejects_out_of_order_build_without_restarting(t *testing.T) {
	// Given
	current := releaseFor(9, []byte("installed"))
	paths := testPaths(t, []byte("installed"), current)
	restarts := 0
	paths.restart = func(context.Context) error { restarts++; return nil }

	// When
	err := deploy(context.Background(), bytes.NewReader(testPayload(8, []byte("older"))), paths)

	// Then
	if err == nil {
		t.Fatal("older build was accepted")
	}
	assertFile(t, paths.binaryPath, []byte("installed"))
	assertCurrent(t, paths.stateDir, current)
	if restarts != 0 {
		t.Fatalf("restart count = %d, want 0", restarts)
	}
}

func Test_deploy_rejects_digest_mismatch_before_replacing_binary(t *testing.T) {
	// Given
	paths := testPaths(t, []byte("old binary"), release{})
	paths.restart = func(context.Context) error { return nil }
	payload := testPayload(1, []byte("new binary"))
	headerEnd := bytes.IndexByte(payload, '\n')
	fields := strings.Fields(string(payload[:headerEnd]))
	fields[3] = strings.Repeat("0", 64)
	payload = append([]byte(fmt.Sprintf("%s %s %s %s\n", fields[0], fields[1], fields[2], fields[3])), []byte("new binary")...)

	// When
	err := deploy(context.Background(), bytes.NewReader(payload), paths)

	// Then
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("deploy error = %v, want digest mismatch", err)
	}
	assertFile(t, paths.binaryPath, []byte("old binary"))
}

func Test_deploy_rejects_trailing_bytes_before_replacing_binary(t *testing.T) {
	// Given
	paths := testPaths(t, []byte("old binary"), release{})
	paths.restart = func(context.Context) error { return nil }
	payload := append(testPayload(1, []byte("new binary")), 'x')

	// When
	err := deploy(context.Background(), bytes.NewReader(payload), paths)

	// Then
	if err == nil || !strings.Contains(err.Error(), "exceeds declared size") {
		t.Fatalf("deploy error = %v, want trailing-data rejection", err)
	}
	assertFile(t, paths.binaryPath, []byte("old binary"))
}

func Test_checkDirectory_rejects_group_or_world_writable_parent(t *testing.T) {
	// Given
	sharedTemp := os.TempDir()

	// When
	err := checkDirectory(sharedTemp, true)

	// Then
	if err == nil {
		t.Fatalf("accepted writable directory %s", sharedTemp)
	}
}

func testPaths(t *testing.T, binary []byte, current release) deployPaths {
	t.Helper()
	root := t.TempDir()
	binaryDir := filepath.Join(root, "bin")
	stateDir := filepath.Join(root, "state")
	if err := os.Mkdir(binaryDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	paths := deployPaths{binaryPath: filepath.Join(binaryDir, "cloudkey-lcd"), stateDir: stateDir}
	if binary != nil {
		if err := os.WriteFile(paths.binaryPath, binary, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if current.Build != 0 {
		if err := writeCurrent(filepath.Join(stateDir, "current.json"), current); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func testPayload(build uint64, artifact []byte) []byte {
	digest := sha256.Sum256(artifact)
	return append([]byte(fmt.Sprintf("cloudkey-lcd-v1 %d %d %s\n", build, len(artifact), hex.EncodeToString(digest[:]))), artifact...)
}

func releaseFor(build uint64, artifact []byte) release {
	digest := sha256.Sum256(artifact)
	return release{Build: build, Size: int64(len(artifact)), SHA256: hex.EncodeToString(digest[:])}
}

func assertFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s = %q, want %q", path, got, want)
	}
}

func assertCurrent(t *testing.T, dir string, want release) {
	t.Helper()
	got, err := readCurrent(filepath.Join(dir, "current.json"))
	if err != nil {
		t.Fatalf("read current release: %v", err)
	}
	if got != want {
		t.Fatalf("current release = %+v, want %+v", got, want)
	}
}
