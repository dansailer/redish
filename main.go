// Command redish is a quick, simple and small Redis command line client.
//
// It runs Redis commands given as arguments, with -commands, from standard
// input, or interactively. Run "redish -help" for the flags.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	// Ctrl-C or SIGTERM cancels the context: a running command is aborted,
	// the connection is closed and redish exits with status 130.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv)
	stop()
	os.Exit(code)
}
