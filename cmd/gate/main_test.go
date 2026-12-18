package main

import (
	"os"
	"testing"
)

func TestMainPassesTheExitCodeOn(t *testing.T) {
	before, args := exit, os.Args
	t.Cleanup(func() { exit, os.Args = before, args })
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"gate", "nonsense"}
	main()
	if code != 2 {
		t.Errorf("got exit code %d, want 2", code)
	}
}
