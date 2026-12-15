//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
)

func main() {
	// Let assessment writes return EPIPE even when stdout's reader is gone.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
