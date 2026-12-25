// Command signals says what the Signal Scanner app has recorded. It reads the
// folder of one start of the app, copied from the SD card, and lets rtl_433 name
// who sent each recording. It writes nothing to the disk, and prints how many
// devices of a model there are, but not their numbers.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"flippermanager/internal/signals"
)

// Replaced in tests.
var exit = os.Exit

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	exit(run(ctx, os.Args[1:], os.Stdout))
}

// run is the whole program. It returns the exit code.
func run(ctx context.Context, args []string, out io.Writer) int {
	flags := flag.NewFlagSet("signals", flag.ContinueOnError)
	flags.SetOutput(out)
	flags.Usage = func() {
		fmt.Fprintln(out, "signals [-rtl_433 program] folder")
		flags.PrintDefaults()
	}
	program := flags.String("rtl_433", "", "the `program` that names recordings, if it isn't in one of the usual folders")
	if err := flags.Parse(args); err != nil {
		return 2 // Parse has explained it
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}
	programs := signals.Programs()
	if *program != "" {
		programs = []string{*program}
	}
	find := signals.FindRTL433(programs...)
	if decoder, err := find(ctx); err != nil {
		fmt.Fprintln(out, err)
		return 1
	} else if decoder == nil {
		fmt.Fprintln(out, "rtl_433 isn't there. Install it with: brew install rtl_433")
		return 1
	}
	if err := signals.Print(ctx, out, flags.Arg(0), find); err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	return 0
}
