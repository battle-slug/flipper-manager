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
	"os/exec"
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
	program := flags.String("rtl_433", "rtl_433", "the `program` that names recordings")
	if err := flags.Parse(args); err != nil {
		return 2 // Parse has explained it
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return 2
	}
	rtl433, err := exec.LookPath(*program)
	if err != nil {
		fmt.Fprintf(out, "%v\nInstall it with: brew install rtl_433\n", err)
		return 1
	}
	scan, err := signals.Look(ctx, flags.Arg(0), rtl433)
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	scan.Print(out)
	return 0
}
