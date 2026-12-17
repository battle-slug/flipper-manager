package main

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	page "flippermanager/web"
)

// A wrong option ends the program before it looks for a Flipper or opens a port.
func TestMainPassesTheExitCodeOn(t *testing.T) {
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"flipper-manager", "nonsense"}
	main()
	if code != 2 {
		t.Errorf("got exit code %d, want 2", code)
	}
}

// The port belongs to this test all the time, so main never gets to the Flipper.
func TestMainOpensThePageOfTheManagerThatRuns(t *testing.T) {
	script(t, `printf '%s' "$1" > "$(dirname "$0")/address"`)
	running := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"app":"flipper-manager"}`)
	}))
	defer running.Close()
	want, wantOpened := 0, running.URL
	if _, err := fs.Stat(page.Files(), "index.html"); err != nil {
		want, wantOpened = 1, "" // the page is not built yet
	}
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"flipper-manager", "--port", strings.TrimPrefix(running.URL, "http://127.0.0.1:")}
	main()
	opened, _ := os.ReadFile(filepath.Join(filepath.Dir(opener), "address")) // no file, no address
	if code != want || string(opened) != wantOpened {
		t.Errorf("got exit code %d and opened %q, want %d and %q", code, opened, want, wantOpened)
	}
}

// A program called open can be anywhere in PATH. Only the Mac's own one will do.
func TestKnowsWhereTheMacsProgramIs(t *testing.T) {
	if _, err := exec.LookPath(opener); err != nil || !filepath.IsAbs(opener) {
		t.Errorf("%q is not the full path of a program: %v", opener, err)
	}
}

// script replaces the Mac's own program with one that a test can look into.
func script(t *testing.T, commands string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "open")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+commands+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	usual := opener
	opener = path
	t.Cleanup(func() { opener = usual })
}

func TestOpenBrowserPassesTheAddressOn(t *testing.T) {
	script(t, `printf '%s|' "$#" "$@" > "$(dirname "$0")/arguments"`)
	// A shell would act on the semicolon.
	if err := openBrowser("http://127.0.0.1:50000/;false"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(opener), "arguments"))
	if err != nil || string(got) != "1|http://127.0.0.1:50000/;false|" {
		t.Errorf("the program got %q, %v, want one argument, the address", got, err)
	}
}

func TestOpenBrowserReportsAFailure(t *testing.T) {
	script(t, "exit 1")
	if err := openBrowser("http://127.0.0.1:50000"); err == nil {
		t.Error("no error, although the program failed")
	}
}
