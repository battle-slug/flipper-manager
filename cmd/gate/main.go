// Command gate refuses commits that hold secrets, personal data or untested
// code. Git runs it before every commit and push.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"flippermanager/internal/gate"
)

var exit = os.Exit // replaced in tests

func main() {
	// Ctrl-C at the terminal reaches the gate, but not what the gate runs in a
	// group of programs of its own. The gate stops that, and cleans up.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	code := gate.Main(ctx, ".", os.Args[1:], os.Stdin, os.Stdout)
	stop()
	exit(code)
}
