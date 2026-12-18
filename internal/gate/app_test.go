package gate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The Flipper app has its own tests, which make runs, when the tree has
// flipper-app/Makefile.
func TestCheckCodeRunsTheAppChecks(t *testing.T) {
	t.Run("they pass", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"flipper-app/Makefile": "check:\n\t@touch checked\n"})
		if err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"Makefile"}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "flipper-app/checked")); err != nil {
			t.Errorf("make check did not run in flipper-app: %v", err)
		}
	})
	t.Run("they fail", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"flipper-app/Makefile": "check:\n\t@echo core/bot.c leaves 1 of 18 branches untested\n\t@exit 1\n"})
		err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"Makefile"})
		for _, want := range []string{
			"Refused: the code is not ready.\n\nThe Flipper app's tests or their coverage fail. Run them with: make -C flipper-app check\n",
			"gate: make check: exit status 2\n",
			"core/bot.c leaves 1 of 18 branches untested\n",
		} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got error %v, want one that says %q", err, want)
			}
		}
	})
}

// Without the folder flipper-app there is nothing to run, and make is not
// needed.
func TestCheckCodeLeavesOutATreeWithoutTheApp(t *testing.T) {
	tools := t.TempDir()
	writeFiles(t, tools, map[string]string{"make": "#!/bin/sh\necho make ran\nexit 1\n"})
	if err := os.Chmod(filepath.Join(tools, "make"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"plan.md": "# Plan\n"})
	if err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", nil); err != nil {
		t.Errorf("got error %v", err)
	}
}

// An app whose Makefile is gone would go in with none of its tests run.
func TestCheckCodeRefusesAnAppWithoutItsMakefile(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"flipper-app/README.md": "# The app\n", "flipper-app/core/bot.c": "int bot;\n"})
	err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"README.md", "core"})
	if want := "Refused: the code is not ready.\n\ngate: flipper-app has no Makefile, so its tests can't run"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one that says %q", err, want)
	}
}

// make reads a GNUmakefile or a makefile before the Makefile, so the app's own
// checks would not run. A Mac's disk keeps only one of two names that differ
// only in case, so the names come from Git, and a name like one of them in
// other letters is refused too. Here the folder on disk holds a Makefile that
// passes.
func TestCheckCodeRefusesAMakefileThatMakeMayRead(t *testing.T) {
	for _, c := range []struct {
		names []string
		want  string
	}{
		{[]string{"GNUmakefile", "core"}, "GNUmakefile"},
		{[]string{"GNUmakefile", "Makefile"}, "GNUmakefile"},
		{[]string{"makefile"}, "makefile"},
		{[]string{"Makefile", "makefile"}, "makefile"},
		{[]string{"Makefile", "gnumakefile"}, "gnumakefile"},
		{[]string{"GNUMAKEFILE", "Makefile"}, "GNUMAKEFILE"},
		{[]string{"MAKEFILE", "Makefile"}, "MAKEFILE"},
		{[]string{"Makefile", "makeFile"}, "makeFile"},
	} {
		t.Run(strings.Join(c.names, " and "), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"flipper-app/Makefile": "check:\n\t@echo 7 tests, all passed\n"})
			err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", c.names)
			if want := "Refused: the code is not ready.\n\ngate: flipper-app has a " + c.want + ", which make may read instead of its Makefile"; err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got error %v, want one that says %q", err, want)
			}
		})
	}
}

// The developer's settings for make and the sanitizers must not change what the
// app's checks do. With MAKEFLAGS=n, make would run nothing and pass. Here the
// tests fail, and make writes down what it saw.
func TestTheAppChecksIgnoreTheDevelopersSettings(t *testing.T) {
	ignore := filepath.Join(t.TempDir(), "ignore.mk")
	writeFiles(t, filepath.Dir(ignore), map[string]string{"ignore.mk": ".IGNORE:\n"})
	for _, c := range []struct {
		name string
		env  []string
	}{
		{"make runs nothing", []string{"MAKEFLAGS=n"}},
		{"make touches files instead", []string{"MAKEFLAGS=t"}},
		{"make ignores errors", []string{"MAKEFLAGS=i"}},
		{"make replaces a variable", []string{"MAKEFLAGS=SANITIZE=-fsanitize=undefined"}},
		{"the environment replaces a variable", []string{"MAKEFLAGS=e", "SANITIZE=-fsanitize=undefined"}},
		{"make reads another makefile first", []string{"MAKEFILES=" + ignore}},
		{"the flags of GNU make 4", []string{"GNUMAKEFLAGS=i"}},
		{"make thinks another make started it", []string{"MAKELEVEL=5"}},
		{"AddressSanitizer's options", []string{"ASAN_OPTIONS=exitcode=0"}},
		{"UndefinedBehaviorSanitizer's options", []string{"UBSAN_OPTIONS=exitcode=0"}},
		{"where coverage goes", []string{"LLVM_PROFILE_FILE=elsewhere.profraw"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, v := range c.env {
				name, value, _ := strings.Cut(v, "=")
				t.Setenv(name, value)
			}
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"flipper-app/Makefile": "SANITIZE = -fsanitize=address,undefined\ncheck:\n" +
				"\t@echo $(MAKELEVEL) $(SANITIZE) $$GNUMAKEFLAGS $$ASAN_OPTIONS $$UBSAN_OPTIONS $$LLVM_PROFILE_FILE > seen\n" +
				"\t@echo the tests fail; exit 1\n"})
			err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"Makefile"})
			if err == nil || !strings.Contains(err.Error(), "\nthe tests fail\n") {
				t.Errorf("got error %v, want the tests' failure", err)
			}
			seen, _ := os.ReadFile(filepath.Join(dir, "flipper-app/seen"))
			if want := "0 -fsanitize=address,undefined\n"; string(seen) != want {
				t.Errorf("make saw %q, want %q", seen, want)
			}
		})
	}
}

// make, the compilers and the sanitizers read many more variables. Some switch
// a sanitizer off or let failed tests pass: LSAN_OPTIONS can tell
// AddressSanitizer to go on after a report, and CCC_OVERRIDE_OPTIONS changes
// every call of clang. So make gets only what it needs: where programs and
// temporary files are, the home folder that Homebrew needs, Xcode's folder and
// the language. Here a stand-in for make writes down what it got.
func TestTheAppChecksSeeOnlyWhatMakeNeeds(t *testing.T) {
	tools := t.TempDir()
	writeFiles(t, tools, map[string]string{"make": "#!/bin/sh\nenv > seen\n"})
	if err := os.Chmod(filepath.Join(tools, "make"), 0o755); err != nil {
		t.Fatal(err)
	}
	needed := map[string]string{
		"PATH": tools + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME": t.TempDir(), "TMPDIR": t.TempDir(), "DEVELOPER_DIR": t.TempDir(),
		"LANG": "en_US.UTF-8", "LC_ALL": "en_US.UTF-8", "LC_CTYPE": "UTF-8",
	}
	others := map[string]string{
		"LSAN_OPTIONS":          "abort_on_error=0:exitcode=0",
		"CCC_OVERRIDE_OPTIONS":  "#x-fsanitize=undefined",
		"COMPILER_PATH":         t.TempDir(),
		"CPATH":                 t.TempDir(),
		"C_INCLUDE_PATH":        t.TempDir(),
		"LIBRARY_PATH":          t.TempDir(),
		"PERL5OPT":              "-w",
		"A_SETTING_OF_ANY_TOOL": "on",
	}
	for _, env := range []map[string]string{needed, others} {
		for name, value := range env {
			t.Setenv(name, value)
		}
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"flipper-app/Makefile": "check:\n"})
	if err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"Makefile"}); err != nil {
		t.Fatal(err)
	}
	seen, err := os.ReadFile(filepath.Join(dir, "flipper-app/seen"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(seen), "\n")
	for name, value := range needed {
		if !slices.Contains(lines, name+"="+value) {
			t.Errorf("make did not get %s=%s", name, value)
		}
	}
	for name := range others {
		if slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, name+"=") }) {
			t.Errorf("make got %s", name)
		}
	}
}

// make has a time limit, so that a test that hangs cannot block a commit for
// ever.
func TestTheAppChecksHaveATimeLimit(t *testing.T) {
	shorten(t, "make", 100*time.Millisecond)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"flipper-app/Makefile": "check:\n\t@sleep 5\n"})
	err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"Makefile"})
	if want := "gate: make check: took longer than 100ms and was stopped"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one that says %q", err, want)
	}
}

// make check runs the app's tests, coverage and mutation checks in about 3
// minutes at most, so it gets 5, as Go and the page do (plan U2).
func TestTheAppChecksMayTakeFiveMinutes(t *testing.T) {
	if got, want := limits["make"], 5*time.Minute; got != want {
		t.Errorf("make may take %v, want %v", got, want)
	}
}
