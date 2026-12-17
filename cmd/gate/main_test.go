package main

import (
	"os"
	"testing"
)

func TestMainPassesTheExitCodeOn(t *testing.T) {
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"gate", "nonsense"}
	main()
	if code != 2 {
		t.Errorf("got exit code %d, want 2", code)
	}
}
