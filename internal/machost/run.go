package machost

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// run runs a program and waits for it. A program that ran and exited with an
// error code is not an error here.
func run(ctx context.Context, program string, args ...string) (stdout, stderr string, exit int, err error) {
	var out, complaint output
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Stdout, cmd.Stderr = &out, &complaint
	cmd.Env = []string{"LC_ALL=en_US.UTF-8"} // ps garbles accents without it
	// A helper of the program can keep the output open after the program ended.
	cmd.WaitDelay = 500 * time.Millisecond
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", "", 0, ctx.Err()
	}
	if out.tooLong || complaint.tooLong {
		return "", "", 0, errors.New("too much output")
	}
	if failed, ok := errors.AsType[*exec.ExitError](err); ok {
		exit, err = failed.ExitCode(), nil
	}
	return out.text.String(), complaint.text.String(), exit, err
}

// output collects what a program prints, up to 1 MB. All answers are much
// shorter.
type output struct {
	text    strings.Builder
	tooLong bool
}

func (o *output) Write(p []byte) (int, error) {
	if o.text.Len()+len(p) > 1<<20 {
		o.tooLong = true
		return 0, errors.New("too much output") // closes the pipe, which ends the program
	}
	return o.text.Write(p)
}
