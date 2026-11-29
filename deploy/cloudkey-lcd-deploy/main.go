package main

import (
	"context"
	"fmt"
	"os"
)

const (
	serviceName = "cloudkey-lcd"
	maxBinary   = 64 << 20
)

type release struct {
	Build  uint64 `json:"build"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type deployPaths struct {
	binaryPath           string
	stateDir             string
	requireRootOwnership bool
	restart              func(context.Context) error
}

func main() {
	if len(os.Args) != 1 || os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "cloudkey-lcd-deploy must run as root with no arguments")
		os.Exit(2)
	}
	paths := deployPaths{
		binaryPath:           "/usr/local/bin/cloudkey-lcd",
		stateDir:             "/var/lib/cloudkey-lcd-deploy",
		requireRootOwnership: true,
		restart:              restartLCD,
	}
	if err := deploy(context.Background(), os.Stdin, paths); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
