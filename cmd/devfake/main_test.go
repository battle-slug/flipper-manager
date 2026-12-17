package main

import (
	"os"
	"testing"
)

func TestMainPassesTheExitCodeOn(t *testing.T) {
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"devfake", "nonsense"}
	main()
	if code != 2 {
		t.Errorf("got exit code %d, want 2", code)
	}
}

// People and browser tests open the page themselves.
func TestOpeningNoBrowserIsNoFailure(t *testing.T) {
	if err := openNoBrowser("http://127.0.0.1:50000"); err != nil {
		t.Error(err)
	}
}
