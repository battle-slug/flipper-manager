package gate

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// manifest returns the application.fam of an app.
func manifest(appid string) string {
	return "# An app for ufbt.\nApp(\n    appid=\"" + appid + "\",\n    name=\"Front Door\",\n)\n"
}

// appsIn lets the gate look for apps in a Git tree that holds files, by path. The
// disk of a Mac could not hold all of them. A path can come after a mode.
func appsIn(t *testing.T, files map[string]string) ([]string, error) {
	t.Helper()
	g := gate{ctx: t.Context(), dir: t.TempDir()}
	git := func(input string, args ...string) string {
		t.Helper()
		out, err := g.git(strings.NewReader(input), args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	git("", "init", "-q")
	for file, content := range files {
		mode, name, found := strings.Cut(file, " ")
		if !found {
			mode, name = "100644", file
		}
		id := git(content, "hash-object", "-w", "--stdin")
		git(mode+" "+id+"\t"+name+"\n", "update-index", "--index-info")
	}
	return g.apps(git("", "write-tree"))
}

// with returns files with the paths added. An application.fam gets the name of
// its folder, as it should.
func with(files map[string]string, paths ...string) map[string]string {
	all := map[string]string{}
	maps.Copy(all, files)
	for _, file := range paths {
		all[file] = manifest(path.Base(path.Dir(file)))
	}
	return all
}

// Each app has a folder in flipper-apps that is named after it. Their order is
// the one in which they are tested.
func TestAppsAreFoundByName(t *testing.T) {
	door := with(nil, "flipper-apps/door/Makefile", "flipper-apps/door/application.fam")
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"no app", with(nil, "plan.md", "docs/Notes.md", "docs/notes.md", "tools/makefile", "120000 link", "160000 lib"), nil},
		{"an app", with(door, "flipper-apps/door/core/bot.c", "flipper-apps/door/core/makefile"), []string{"flipper-apps/door"}},
		{"what may be beside the apps", with(door, "flipper-apps/README.md"), []string{"flipper-apps/door"}},
		{"three apps", with(door, "flipper-apps/door_2/Makefile", "flipper-apps/door_2/application.fam", "flipper-apps/bell/Makefile", "flipper-apps/bell/application.fam"),
			[]string{"flipper-apps/bell", "flipper-apps/door", "flipper-apps/door_2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got, err := appsIn(t, c.files); err != nil || !slices.Equal(got, c.want) {
				t.Errorf("got %q and error %v, want %q", got, err, c.want)
			}
		})
	}
}

// An app that the checks miss would go in untested. A Mac's disk keeps only one
// of two names that differ only in case, and a link leads out of the staged copy,
// so there the checks could read another file than the commit holds.
func TestAppsThatTheChecksWouldMissAreRefused(t *testing.T) {
	door := with(nil, "flipper-apps/door/Makefile", "flipper-apps/door/application.fam")
	lost := with(nil, "flipper-apps/door/application.fam") // its Makefile
	const (
		outside = " is outside flipper-apps/<appid>, where the checks look for apps. Move the app's folder there"
		old     = "gate: flipper-app is no longer checked. Every app has a folder of its own, such as flipper-apps/sd_card_reader"
		other   = " does not belong there. flipper-apps holds a folder for each app, named after its appid in a-z, 0-9 and _, and beside them only README.md"
		link    = ", so the commit does not hold its content. Put the files themselves there"
		instead = ", which make may read instead of its Makefile"
	)
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"an app in another folder", with(door, "tools/lamp/application.fam"), "gate: tools/lamp/application.fam" + outside},
		{"an app at the top", with(nil, "application.fam", "Makefile"), "gate: application.fam" + outside},
		{"an app without a folder of its own", with(nil, "flipper-apps/application.fam"), "gate: flipper-apps/application.fam" + outside},
		{"an app in an app", with(door, "flipper-apps/door/lamp/application.fam"), "gate: flipper-apps/door/lamp/application.fam" + outside},
		{"an app in other letters", with(nil, "tools/lamp/Application.FAM"), "gate: tools/lamp/Application.FAM" + outside},

		{"the old folder", with(door, "flipper-app/Makefile"), old},
		{"the old folder in other letters", with(door, "Flipper-App/core/bot.c"), old},
		{"a link to the new folder", with(door, "120000 flipper-app"), old},

		{"flipper-apps in other letters", with(door, "Flipper-Apps/door/Makefile"), "gate: Flipper-Apps must be spelled flipper-apps"},
		{"a link", with(door, "120000 flipper-apps/door/core/bot.c"), "gate: flipper-apps/door/core/bot.c is a symlink" + link},
		{"a link to an app", with(door, "120000 flipper-apps/lamp"), "gate: flipper-apps/lamp is a symlink" + link},
		{"a link to all apps", with(nil, "120000 flipper-apps"), "gate: flipper-apps is a symlink" + link},
		{"a submodule", with(door, "160000 flipper-apps/door/lib/usb"), "gate: flipper-apps/door/lib/usb is a submodule" + link},
		{"a submodule for an app", with(door, "160000 flipper-apps/lamp"), "gate: flipper-apps/lamp is a submodule" + link},

		{"a folder with a capital letter", with(door, "flipper-apps/Door/Makefile"), "gate: flipper-apps/Door" + other},
		{"a folder with a hyphen", with(door, "flipper-apps/door-2/Makefile"), "gate: flipper-apps/door-2" + other},
		{"a folder that is called like a file", with(door, "flipper-apps/README.md/Makefile"), "gate: flipper-apps/README.md" + other},
		{"another file", with(door, "flipper-apps/notes.md"), "gate: flipper-apps/notes.md" + other},
		{"a file that is called like an app", with(door, "flipper-apps/lamp"), "gate: flipper-apps/lamp" + other},
		{"a README in other letters", with(door, "flipper-apps/README.md", "flipper-apps/readme.md"), "gate: flipper-apps/readme.md" + other},

		{"two files whose names differ only in case", with(door, "flipper-apps/door/core/Bot.c", "flipper-apps/door/core/bot.c"),
			"gate: flipper-apps/door/core/Bot.c and flipper-apps/door/core/bot.c differ only in case, and a Mac's disk keeps only one of them"},
		{"two folders whose names differ only in case", with(door, "flipper-apps/door/Core/bot.c", "flipper-apps/door/core/usb.c"),
			"gate: flipper-apps/door/Core and flipper-apps/door/core differ only in case, and a Mac's disk keeps only one of them"},

		{"an app without its application.fam", with(nil, "flipper-apps/door/Makefile"), "gate: flipper-apps/door has no application.fam, so its name can't be checked"},
		{"an application.fam in other letters", with(nil, "flipper-apps/door/Makefile", "flipper-apps/door/Application.fam"),
			"gate: flipper-apps/door has an Application.fam, which must be spelled application.fam"},
		{"two of them", with(door, "flipper-apps/door/application.FAM"), "gate: flipper-apps/door has an application.FAM, which must be spelled application.fam"},
		{"a second app that is not ready", with(door, "flipper-apps/lamp/application.fam"), "gate: flipper-apps/lamp has no Makefile, so its tests can't run"},

		{"an app without its Makefile", with(lost, "flipper-apps/door/core/bot.c"), "gate: flipper-apps/door has no Makefile, so its tests can't run"},
		// make reads a GNUmakefile or a makefile before the Makefile, so the app's
		// own checks would not run.
		{"GNUmakefile", with(lost, "flipper-apps/door/GNUmakefile"), "gate: flipper-apps/door has a GNUmakefile" + instead},
		{"GNUmakefile and Makefile", with(door, "flipper-apps/door/GNUmakefile"), "gate: flipper-apps/door has a GNUmakefile" + instead},
		{"makefile", with(lost, "flipper-apps/door/makefile"), "gate: flipper-apps/door has a makefile" + instead},
		{"Makefile and makefile", with(door, "flipper-apps/door/makefile"), "gate: flipper-apps/door has a makefile" + instead},
		{"Makefile and gnumakefile", with(door, "flipper-apps/door/gnumakefile"), "gate: flipper-apps/door has a gnumakefile" + instead},
		{"GNUMAKEFILE and Makefile", with(door, "flipper-apps/door/GNUMAKEFILE"), "gate: flipper-apps/door has a GNUMAKEFILE" + instead},
		{"MAKEFILE and Makefile", with(door, "flipper-apps/door/MAKEFILE"), "gate: flipper-apps/door has a MAKEFILE" + instead},
		{"Makefile and makeFile", with(door, "flipper-apps/door/makeFile"), "gate: flipper-apps/door has a makeFile" + instead},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got, err := appsIn(t, c.files); err == nil || err.Error() != c.want {
				t.Errorf("got %q and error %v, want the error %q", got, err, c.want)
			}
		})
	}
}

// The folder of an app and its appid have the same name. The gate cannot tell
// what a manifest means that has a line it does not know.
func TestAnAppHasTheNameOfItsFolder(t *testing.T) {
	for _, c := range []struct {
		name, file, content, want string
	}{
		{"another appid", "application.fam", manifest("lamp"),
			`gate: flipper-apps/door/application.fam has the appid "lamp", but an app's folder is named after its appid`},
		{"no appid", "application.fam", "App(\n    name=\"door\",\n)\n",
			`gate: flipper-apps/door/application.fam has the appid "", but an app's folder is named after its appid`},
		{"a line that the gate does not know", "application.fam", "App(\n    appid=\"do\" \"or\",\n)\n",
			`gate: flipper-apps/door/application.fam: cannot read line 2: "    appid=\"do\" \"or\","`},
		{"a folder", "application.fam/notes.md", "", "flipper-apps/door/application.fam: bad file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"flipper-apps/door/Makefile": "", "flipper-apps/door/" + c.file: c.content}
			if got, err := appsIn(t, files); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %q and error %v, want one that says %q", got, err, c.want)
			}
		})
	}
}

func TestReadSettings(t *testing.T) {
	got, err := ReadSettings(`# The app for ufbt.

App(
    appid="front_door",
    name="Front Door",
    apptype=FlipperAppType.EXTERNAL,
    requires=["gui"],
    # Two pages of 1 KiB.
    stack_size=2 * 1024,
    order=10,
    fap_version=(0, 1),
    fap_description="",
    sources=["flipper/*.c", "core/*.c"],
)

# The end.
`)
	want := map[string]string{
		"appid": "front_door", "name": "Front Door", "apptype": "FlipperAppType.EXTERNAL", "requires": `["gui"]`, "stack_size": "2 * 1024",
		"order": "10", "fap_version": "(0, 1)", "fap_description": "", "sources": `["flipper/*.c", "core/*.c"]`,
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("got %q and error %v, want %q", got, err, want)
	}
}

// ufbt runs an application.fam as a Python program, which could work out
// anything. A line that could mean something else than it seems to is refused.
func TestReadSettingsRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"a value that is worked out", "App(\n    appid=\"front\" + \"_door\",\n)\n", `cannot read line 2: "    appid=\"front\" + \"_door\","`},
		{"an escape", "App(\n    appid=\"front\\x5fdoor\",\n)\n", "cannot read line 2"},
		{"other quotes", "App(\n    appid='front_door',\n)\n", "cannot read line 2"},
		{"a remark after a value", "App(\n    appid=\"door\",  # the front one\n)\n", "cannot read line 2"},
		{"other spaces", "App(\n    appid = \"door\",\n)\n", "cannot read line 2"},
		{"a tab", "App(\n\tappid=\"door\",\n)\n", "cannot read line 2"},
		{"the line ends of Windows", "App(\r\n    appid=\"door\",\r\n)\r\n", "cannot read line 1"},
		{"a list over two lines", "App(\n    sources=[\n        \"core/*.c\"],\n)\n", "cannot read line 2"},
		{"another program", "import os\nApp(\n    appid=\"door\",\n)\n", "cannot read line 1"},
		{"a setting before the app", "    appid=\"lamp\",\nApp(\n    appid=\"door\",\n)\n", "cannot read line 1"},
		{"a setting after the app", "App(\n    appid=\"door\",\n)\n    appid=\"lamp\",\n", "cannot read line 4"},
		{"a second app", "App(\n    appid=\"door\",\n)\nApp(\n    name=\"Lamp\",\n)\n", "cannot read line 4"},
		{"an app in an app", "App(\nApp(\n    appid=\"door\",\n)\n", "cannot read line 2"},
		{"a setting twice", "App(\n    fap_author=\"\",\n    fap_author=\"jane-codes\",\n)\n", "line 3 sets fap_author again"},
		{"an app without an end", "App(\n    appid=\"door\",\n", "its App(...) is missing or has no end"},
		{"an empty file", "", "its App(...) is missing or has no end"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, err := ReadSettings(c.text); err == nil || !strings.HasPrefix(err.Error(), c.want) {
				t.Errorf("got %q and error %v, want one that says %q", got, err, c.want)
			}
		})
	}
}

// Every Flipper app has its own tests, which make runs in its folder.
func TestCheckCodeRunsTheAppChecks(t *testing.T) {
	t.Run("they pass", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"flipper-apps/door/Makefile": "check:\n\t@touch checked\n"})
		if err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"flipper-apps/door"}, io.Discard); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "flipper-apps/door/checked")); err != nil {
			t.Errorf("make check did not run in flipper-apps/door: %v", err)
		}
	})
	t.Run("they fail", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"flipper-apps/door/Makefile": "check:\n\t@echo core/bot.c leaves 1 of 18 branches untested\n\t@exit 1\n"})
		err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"flipper-apps/door"}, io.Discard)
		for _, want := range []string{
			"Refused: the code is not ready.\n\nThe tests of flipper-apps/door or their coverage fail. Run them with: make -C flipper-apps/door check\n",
			"gate: make check: exit status 2\n",
			"core/bot.c leaves 1 of 18 branches untested\n",
		} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got error %v, want one that says %q", err, want)
			}
		}
	})
}

// One app's tests use every core, so the apps take turns. The gate says how
// long each took.
func TestTheAppsTakeTurns(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"flipper-apps/bell/Makefile": "check:\n\t@echo bell begins >> ../turns\n\t@echo bell ends >> ../turns\n",
		"flipper-apps/door/Makefile": "check:\n\t@echo door begins >> ../turns\n\t@echo door fails >> ../turns; exit 1\n",
		"flipper-apps/lamp/Makefile": "check:\n\t@echo lamp begins >> ../turns\n",
	})
	var out strings.Builder
	err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"flipper-apps/bell", "flipper-apps/door", "flipper-apps/lamp"}, &out)
	if want := "The tests of flipper-apps/door or their coverage fail."; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one that says %q", err, want)
	}
	turns, _ := os.ReadFile(filepath.Join(dir, "flipper-apps/turns"))
	if want := "bell begins\nbell ends\ndoor begins\ndoor fails\n"; string(turns) != want {
		t.Errorf("got the turns %q, want %q", turns, want)
	}
	if want := regexp.MustCompile(`^make -C flipper-apps/bell check took \d+s\nmake -C flipper-apps/door check took \d+s\n$`); !want.MatchString(out.String()) {
		t.Errorf("the gate printed %q, want it to match %s", out.String(), want)
	}
}

// Each app has the whole time limit for itself. Here two apps take more than
// half of it each. A busy Mac can need a longer one to start make.
func TestEachAppHasItsOwnTimeLimit(t *testing.T) {
	for limit := 200 * time.Millisecond; ; limit *= 2 {
		shorten(t, "make", limit)
		dir, check := t.TempDir(), fmt.Sprintf("check:\n\t@sleep %.2f\n", 0.6*limit.Seconds())
		writeFiles(t, dir, map[string]string{"flipper-apps/bell/Makefile": check, "flipper-apps/door/Makefile": check})
		err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"flipper-apps/bell", "flipper-apps/door"}, io.Discard)
		if err == nil {
			return
		}
		if limit > 5*time.Second {
			t.Fatal(err)
		}
	}
}

// Without an app there is nothing to run, and make is not needed.
func TestCheckCodeLeavesOutATreeWithoutTheApp(t *testing.T) {
	tools := t.TempDir()
	writeFiles(t, tools, map[string]string{"make": "#!/bin/sh\necho make ran\nexit 1\n"})
	if err := os.Chmod(filepath.Join(tools, "make"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"plan.md": "# Plan\n"})
	if err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", nil, io.Discard); err != nil {
		t.Errorf("got error %v", err)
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
			writeFiles(t, dir, map[string]string{"flipper-apps/door/Makefile": "SANITIZE = -fsanitize=address,undefined\ncheck:\n" +
				"\t@echo $(MAKELEVEL) $(SANITIZE) $$GNUMAKEFLAGS $$ASAN_OPTIONS $$UBSAN_OPTIONS $$LLVM_PROFILE_FILE > seen\n" +
				"\t@echo the tests fail; exit 1\n"})
			err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"flipper-apps/door"}, io.Discard)
			if err == nil || !strings.Contains(err.Error(), "\nthe tests fail\n") {
				t.Errorf("got error %v, want the tests' failure", err)
			}
			seen, _ := os.ReadFile(filepath.Join(dir, "flipper-apps/door/seen"))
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
	writeFiles(t, dir, map[string]string{"flipper-apps/door/Makefile": "check:\n"})
	if err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"flipper-apps/door"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	seen, err := os.ReadFile(filepath.Join(dir, "flipper-apps/door/seen"))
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
	writeFiles(t, dir, map[string]string{"flipper-apps/door/Makefile": "check:\n\t@sleep 5\n"})
	err := checkCode(t.Context(), dir, filepath.Join(t.TempDir(), "coverage"), "", []string{"flipper-apps/door"}, io.Discard)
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
