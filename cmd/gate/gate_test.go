package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"flippermanager/internal/gate"
)

const testIdentity = "[user]\n\tname = jane-codes\n\temail = 1234567+jane-codes@users.noreply.github.com\n"

// asHook is set when Git runs this test program as the gate, from a hook in a
// made-up repository.
const asHook = "GATE_TEST_HOOK"

// TestMain keeps the user's own Git settings away from the tests, and the
// tests away from the user's repository.
func TestMain(m *testing.M) {
	if os.Getenv(asHook) != "" {
		main() // it ends the program
	}
	for _, setting := range os.Environ() {
		if name, _, _ := strings.Cut(setting, "="); strings.HasPrefix(name, "GIT_") {
			os.Unsetenv(name)
		}
	}
	dir, err := os.MkdirTemp("", "gate-test-")
	if err != nil {
		panic(err)
	}
	config := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(config, []byte(testIdentity+"[init]\n\tdefaultBranch = main\n"), 0o600); err != nil {
		panic(err)
	}
	os.Setenv("GIT_CONFIG_GLOBAL", config)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	os.Setenv("TZ", "UTC")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// repo is a real Git repository. What is staged in a new one passes every check.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	r := repo{t, filepath.Join(t.TempDir(), "made-up project")}
	if err := os.Mkdir(r.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git("init", "-q")
	r.write(".git/info/private-terms", "Testville\n")
	r.write("plan.md", "# Plan\n")
	r.git("add", ".")
	return r
}

// newModule returns a repository with a small Go module.
func newModule(t *testing.T) repo {
	t.Helper()
	r := newRepo(t)
	r.write("go.mod", "module example.com/m\n\ngo 1.26\n")
	r.write("sum.go", "package m\n\nfunc Sum(a, b int) int { return a + b }\n")
	r.write("sum_test.go", "package m\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum(2, 3) != 5 {\n\t\tt.Error(\"wrong sum\")\n\t}\n}\n")
	r.git("add", ".")
	return r
}

func (r repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func (r repo) write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// expect runs the gate. An empty want means that it must accept.
func (r repo) expect(want string, args ...string) string {
	r.t.Helper()
	return r.expectFor("", want, args...)
}

// expectFor runs the gate with the input that Git gives a hook, and returns
// what it printed.
func (r repo) expectFor(input, want string, args ...string) string {
	r.t.Helper()
	var out strings.Builder
	code := gate.Main(r.t.Context(), r.dir, args, strings.NewReader(input), &out)
	switch {
	case want == "" && code != 0:
		r.t.Errorf("gate %s refused:\n%s", strings.Join(args, " "), out.String())
	case want != "" && code != 1:
		r.t.Errorf("gate %s: got exit code %d, want 1\n%s", strings.Join(args, " "), code, out.String())
	case !strings.Contains(out.String(), want):
		r.t.Errorf("gate %s: got\n%s\nwant it to mention %q", strings.Join(args, " "), out.String(), want)
	}
	return out.String()
}

// A made-up key, put together from parts so that this file passes the checks.
const token = "gh" + "p_" + "x7Kq2mV9bT4wLs8RzN3cYd6HfJ1gPa5EuQ0i"

func TestPreCommitRefusesPrivateData(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r repo)
		want   string
	}{
		{"a word from the private list", func(r repo) { r.write("notes.md", "Meet in\nTestville\n"); r.git("add", ".") },
			"\n  notes.md:2: a word from your private list\n"},
		{"what is staged counts, not what is on disk", func(r repo) {
			r.write("notes.md", "Testville")
			r.git("add", ".")
			r.write("notes.md", "nothing private")
		}, "notes.md:1: a word from your private list"},
		{"a key", func(r repo) { r.write("config.yaml", "a: 1\ntoken: "+token+"\n"); r.git("add", ".") },
			"config.yaml:2: a secret (github-pat)"},
		{"a key in a folder with a private name", func(r repo) { r.write("testville/config.yaml", "token: "+token); r.git("add", ".") },
			"\n  ***/config.yaml:1: a secret (github-pat)"},
		{"a key marked as allowed", func(r repo) { r.write("config.yaml", "token: "+token+" # gitleaks:allow\n"); r.git("add", ".") },
			"config.yaml:1: a secret (github-pat)"},
		{"a key in a recorded response", func(r repo) { r.write("testdata/session.bin", "\x00\ntoken "+token); r.git("add", ".") },
			"testdata/session.bin:2: a secret (github-pat)"},
		{"a key next to a file that begins like a PDF, all of which gitleaks would skip", func(r repo) {
			r.write("a.txt", "%PDF-1.4\n")
			r.write("config.yaml", "token: "+token)
			r.git("add", ".")
		}, "config.yaml:1: a secret (github-pat)"},
		{"a link to a private folder", func(r repo) {
			if err := os.Symlink("/Users/"+"jane/notes", filepath.Join(r.dir, "notes")); err != nil {
				r.t.Fatal(err)
			}
			r.git("add", ".")
		}, "notes:1: a home folder path"},
		{"a file that Git was told to leave alone", func(r repo) {
			r.write("notes.md", "Testville")
			r.git("add", ".")
			r.git("update-index", "--skip-worktree", "notes.md")
		}, "notes.md:1: a word from your private list"},
		{"a real author name", func(r repo) { r.git("config", "user.name", "Jane Q. Doe") },
			"author: a name that is not the GitHub user name"},
		{"another account than the one of the first commit", func(r repo) {
			r.git("commit", "-qm", "feat: add sums")
			r.git("config", "user.name", "work-codes")
			r.git("config", "user.email", "99+work-codes@users.noreply.github.com")
		}, "author: a GitHub account that did not start this repository"},
		{"a real email address", func(r repo) { r.git("config", "user.email", "jane.doe@example.com") },
			"committer: an email address that is not GitHub's no-reply address"},
		{"the account of a project that was fetched", func(r repo) {
			other := repo{r.t, filepath.Join(r.t.TempDir(), "other")}
			r.git("init", "-q", other.dir)
			other.git("-c", "user.name=work-codes", "-c", "user.email=99+work-codes@users.noreply.github.com", "commit", "-q", "--allow-empty", "-m", "docs: plan")
			r.git("fetch", "-q", other.dir, "main:refs/remotes/other/main")
			r.git("commit", "-qm", "feat: add sums")
			r.git("config", "user.name", "work-codes")
			r.git("config", "user.email", "99+work-codes@users.noreply.github.com")
		}, "author: a GitHub account that did not start this repository"},
		{"the committer, not the author, of the first commit", func(r repo) {
			r.git("-c", "user.name=work-codes", "-c", "user.email=99+work-codes@users.noreply.github.com", "commit", "-qm", "feat: add sums",
				"--author", "jane-codes <1234567+jane-codes@users.noreply.github.com>")
			r.git("config", "user.name", "work-codes")
			r.git("config", "user.email", "99+work-codes@users.noreply.github.com")
		}, "author: a GitHub account that did not start this repository"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			c.change(r)
			r.expect(c.want, "pre-commit")
		})
	}
}

// The checks ask this Mac for its own names every time.
func TestPreCommitRefusesThisMacsOwnNames(t *testing.T) {
	r := newRepo(t)
	r.replace("id", `if [ "$1" = -un ]; then echo janeq; exit; fi`)
	r.replace("scutil", "echo Janes-Test-Mac; exit")
	r.write("notes.md", "owner: janeq\nhost: janes-test-mac\n")
	r.git("add", "notes.md")
	if out := r.expect("notes.md:1: your login name", "pre-commit"); !strings.Contains(out, "notes.md:2: this Mac's name") {
		t.Errorf("got\n%s\nwant it to name this Mac's name too", out)
	}
}

// A setting that somebody makes to allow one false alarm must not switch off
// the search for keys.
func TestPreCommitIgnoresOtherGitleaksSettings(t *testing.T) {
	const noRules = "[allowlist]\npaths = ['testdata/x']\n"
	for _, c := range []struct {
		name   string
		change func(r repo)
	}{
		{"a settings file in the folder", func(r repo) { r.write(".gitleaks.toml", noRules) }},
		{"the user's own settings", func(r repo) {
			file := filepath.Join(r.t.TempDir(), "gitleaks.toml")
			if err := os.WriteFile(file, []byte(noRules), 0o600); err != nil {
				r.t.Fatal(err)
			}
			r.t.Setenv("GITLEAKS_CONFIG", file)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRepo(t)
			r.write("config.yaml", "token: "+token)
			c.change(r)
			r.git("add", ".")
			r.expect("config.yaml:1: a secret (github-pat)", "pre-commit")
		})
	}
}

// gitleaks gets all files as one text. The name of a key at the end of one file
// and random text at the beginning of the next are no key.
func TestPreCommitLooksForKeysInEachFile(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("a.yaml", "api_key:")
	r.write("b.txt", token[4:])
	r.git("add", ".")
	r.expect("", "pre-commit")
}

// Nearly every test of a WebSocket handshake uses this key from the standard.
func TestPreCommitAcceptsTheSampleKeyOfTheWebSocketStandard(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	const sample = "dGhlIHNhbXBsZSBub25jZQ=="
	for key, want := range map[string]string{sample: "", token[4:16] + sample: "request.txt:1: a secret", sample + token[4:16]: "request.txt:1: a secret"} {
		r.write("request.txt", `"Sec-WebSocket-Key": "`+key+`"`)
		r.git("add", ".")
		r.expect(want, "pre-commit")
	}
}

func TestPreCommitRefusesALocalTimeZone(t *testing.T) {
	t.Setenv("TZ", "JST-9")
	newRepo(t).expect("author: your time zone", "pre-commit")
}

func TestPreCommitChecksTheCommitterOnItsOwn(t *testing.T) {
	t.Setenv("GIT_COMMITTER_NAME", "Jane Q. Doe")
	newRepo(t).expect("committer: a name that is not the GitHub user name", "pre-commit")
}

func TestPreCommitIgnoresWhatIsNotStaged(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r repo)
	}{
		{"a file that Git does not know", func(r repo) { r.write("notes.md", "Testville") }},
		{"a file that git add -N only announces", func(r repo) { r.write("notes.md", "Testville"); r.git("add", "-N", "notes.md") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			c.change(r)
			r.expect("", "pre-commit")
		})
	}
}

// The hook runs the gate's code from the work folder, and go run also compiles
// files that Git does not know. So a change there that is not staged would check
// the commit with code that the commit does not hold. With -a and with a path,
// Git gives the hook a staging area of its own.
func TestPreCommitRefusesChecksThatAreNotStaged(t *testing.T) {
	changed := func(r repo) { r.write("internal/gate/gate.go", "package gate // new\n") }
	staged := func(r repo) { changed(r); r.git("add", "internal/gate") }
	for _, c := range []struct {
		name   string
		change func(r repo)
		commit string // what comes after git commit
		want   string // the file that is refused, if any
	}{
		{"a changed file goes in with -a", changed, "-a", ""},
		{"a staged file goes in", staged, "", ""},
		{"a new file stays out with -a", func(r repo) { r.write("cmd/gate/new.go", "package main\n") }, "-a", "cmd/gate/new.go"},
		{"a changed file stays out with a path", changed, "plan.md", "internal/gate/gate.go"},
		{"a staged file stays out with a path", staged, "plan.md", "internal/gate/gate.go"},
		{"a staged file that changed again", func(r repo) { staged(r); r.write("internal/gate/gate.go", "package gate\n") }, "", "internal/gate/gate.go"},
		{"a file that git add -N only announces", func(r repo) { r.write("cmd/gate/new.go", "package main\n"); r.git("add", "-N", ".") }, "", "cmd/gate/new.go"},
		{"a lost file", func(r repo) { r.git("rm", "-q", "internal/gate/gate.go"); r.git("reset", "-q", "--", "internal") }, "", "internal/gate/gate.go"},
		{"go.mod", func(r repo) { r.write("go.mod", "module example.com/m\n") }, "", "go.mod"},
		{"go.sum", func(r repo) { r.write("go.sum", "\n") }, "", "go.sum"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			r.write("cmd/gate/main.go", "package main\n")
			r.write("internal/gate/gate.go", "package gate\n")
			r.git("add", ".")
			r.git("commit", "-qm", "docs: plan")
			r.hook("pre-commit", asHook+"=1 exec '"+os.Args[0]+"' pre-commit")
			r.git("config", "status.showUntrackedFiles", "no") // the user's own setting
			r.write("plan.md", "# A better plan\n")
			r.git("add", "plan.md")
			c.change(r)
			commit := append([]string{"commit", "-qm", "docs: better plan"}, strings.Fields(c.commit)...)
			if c.want == "" {
				r.git(commit...)
				return
			}
			r.expectStopped("gate: the checks' own code has changes that are not staged, and they would check this commit. Stage them or undo them:\n  "+c.want+"\n", commit...)
		})
	}
}

// A branch made on Linux can hold both names. The disk of a Mac cannot.
func TestPreCommitAcceptsNamesThatDifferOnlyInCase(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	for name, content := range map[string]string{"docs/Notes.md": "one", "docs/notes.md": "two"} {
		r.write("draft", content)
		id := strings.TrimSpace(r.git("hash-object", "-w", "draft"))
		r.git("update-index", "--add", "--cacheinfo", "100644,"+id+","+name)
	}
	r.expect("", "pre-commit")
}

// Git reads the staging area again after the checks, so a file that somebody
// stages in the meantime would get into the commit unchecked.
func TestPreCommitNoticesWhatIsStagedDuringTheCheck(t *testing.T) {
	for _, tool := range []string{"gitleaks", "gofmt"} { // the search for keys, the code checks
		t.Run(tool, func(t *testing.T) {
			r := newModule(t)
			r.write("late.md", "Testville")
			r.replace(tool, "git -C '"+r.dir+"' add late.md")
			r.expect("What is staged changed during the check. Commit again.", "pre-commit")
		})
	}
}

// The staged files can be private, so no copy of them may stay behind.
func TestPreCommitLeavesNothingInTheTemporaryFolder(t *testing.T) {
	r := newRepo(t)
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	r.expect("", "pre-commit")
	r.write("notes.md", "Testville")
	r.git("add", "notes.md")
	r.expect("notes.md:1: a word from your private list", "pre-commit")
	if left, err := os.ReadDir(temp); err != nil || len(left) > 0 {
		t.Errorf("got %v and %v, want an empty temporary folder", left, err)
	}
}

// Ctrl-C, the end of the session and a closed window stop the gate. What it
// started ends with it, and no copy of the staged files stays behind.
func TestASignalStopsTheChecksAndLeavesNothing(t *testing.T) {
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(s.String(), func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			r.writeApp("door", `@sleep 60 & echo $$! > "$$HOME/child"; wait`)
			r.git("add", ".")
			home, temp := t.TempDir(), t.TempDir()
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			var out strings.Builder
			checks := exec.CommandContext(ctx, os.Args[0], "pre-commit")
			checks.Dir, checks.Stdout, checks.Stderr = r.dir, &out, &out
			checks.Env = append(os.Environ(), asHook+"=1", "HOME="+home, "TMPDIR="+temp)
			if err := checks.Start(); err != nil {
				t.Fatal(err)
			}
			child := 0
			for ; child == 0 && ctx.Err() == nil; time.Sleep(time.Millisecond) {
				content, _ := os.ReadFile(filepath.Join(home, "child"))
				child, _ = strconv.Atoi(strings.TrimSpace(string(content)))
			}
			checks.Process.Signal(s)
			checks.Wait()
			if child == 0 {
				t.Fatalf("make did not start:\n%s", out.String())
			}
			if code, want := checks.ProcessState.ExitCode(), "gate: make check: "+s.String()+" signal received"; code != 1 || !strings.Contains(out.String(), want) {
				t.Errorf("got exit code %d and\n%s\nwant 1 and %q", code, out.String(), want)
			}
			// A program ends a moment after the signal.
			for end := time.Now().Add(5 * time.Second); !errors.Is(syscall.Kill(child, 0), syscall.ESRCH); time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					syscall.Kill(child, syscall.SIGKILL)
					t.Fatal("what make started still runs")
				}
			}
			if left, err := os.ReadDir(temp); err != nil || len(left) > 0 {
				t.Errorf("got %v and %v, want an empty temporary folder", left, err)
			}
		})
	}
}

// A folder may be called anything. Only files of these types hold keys or cards.
func TestPreCommitRefusesPrivateTypesForFilesOnly(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("docs/door.key/notes.md", "how the door opens")
	r.git("add", ".")
	r.expect("", "pre-commit")
	r.write("docs/door.key/front.key", "text")
	r.git("add", ".")
	r.expect("docs/door.key/front.key: a type of file that is kept out of the repository", "pre-commit")
}

func TestPreCommitAcceptsACommitWithoutFiles(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.git("rm", "-q", "--cached", "plan.md")
	r.expect("", "pre-commit")
}

func TestPreCommitRefusesUnreadyCode(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r repo)
		want   string
	}{
		{"bad formatting", func(r repo) { r.write("sum.go", "package m\n\nfunc Sum(a,b int) int { return a+b }\n") },
			"sum.go is not formatted"},
		{"code that cannot be read", func(r repo) { r.write("sum.go", "package m\n\nfunc Sum(\n") },
			"Refused: the code is not ready.\n\ngate: gofmt -l: exit status 2\nsum.go:3"},
		{"a mistake that go vet finds", func(r repo) {
			r.write("sum.go", "package m\n\nfunc Sum(a, b int) int {\n\treturn a + b\n\treturn 0\n}\n")
		},
			"unreachable code"},
		{"a failing test", func(r repo) { r.write("sum.go", "package m\n\nfunc Sum(a, b int) int { return a - b }\n") },
			"wrong sum"},
		{"two goroutines that change the same number at once", func(r repo) {
			r.write("sum.go", "package m\n\nfunc Sum(a, b int) int {\n\tsum, done := 0, make(chan bool)\n\tgo func() {\n\t\tsum += a\n\t\tclose(done)\n\t}()\n\tsum += b\n\t<-done\n\treturn sum\n}\n")
		}, "DATA RACE"},
		{"code without a test", func(r repo) {
			r.write("sum.go", "package m\n\nfunc Sum(a, b int) int { return a + b }\n\nfunc Twice(a int) int { return a * 2 }\n")
		}, "example.com/m: tests run 50.0% of the code"},
		{"a package without tests", func(r repo) { r.write("other/other.go", "package other\n\nfunc One() int { return 1 }\n") },
			"example.com/m/other: tests run 0.0% of the code"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newModule(t)
			c.change(r)
			r.git("add", ".")
			r.expect(c.want, "pre-commit")
		})
	}
}

// newModuleWithAGate returns a module like this one: the gate's package, which
// is tested on its own, and another package, which has no tests yet.
func newModuleWithAGate(t *testing.T) repo {
	t.Helper()
	r := newRepo(t)
	r.write("go.mod", "module example.com/m\n\ngo 1.26\n")
	r.write("internal/gate/gate.go", "package gate\n\nfunc One() int { return 1 }\n")
	r.write("internal/gate/gate_test.go", "package gate\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Error(\"wrong number\")\n\t}\n}\n")
	r.write("other/other.go", "package other\n\nfunc Two() int { return 2 }\n")
	r.git("add", ".")
	return r
}

// The gate's own tests start many programs, which sometimes hang or crash under
// the race detector. The coverage of both runs counts.
func TestPreCommitTestsTheGateWithoutTheRaceDetector(t *testing.T) {
	t.Parallel()
	r := newModuleWithAGate(t)
	r.write("internal/gate/race_test.go", "//go:build race\n\npackage gate\n\nimport \"testing\"\n\nfunc TestRace(t *testing.T) { t.Error(\"the race detector is on\") }\n")
	r.git("add", ".")
	r.expect("example.com/m/other: tests run 0.0% of the code", "pre-commit")
	r.write("other/other_test.go", "package other\n\nimport \"testing\"\n\nfunc TestTwo(t *testing.T) {\n\tif Two() != 2 {\n\t\tt.Error(\"wrong two\")\n\t}\n}\n")
	r.git("add", ".")
	r.expect("", "pre-commit")
	r.write("internal/gate/gate.go", "package gate\n\nfunc One() int { return 2 }\n")
	r.git("add", ".")
	r.expect("wrong number", "pre-commit")
}

// Coverage that cannot be read shows nothing, least of all that code is tested.
func TestPreCommitRefusesALostCoverageProfile(t *testing.T) {
	r := newModuleWithAGate(t)
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	r.replace("go", "'"+real+"' \"$@\"; code=$?\nfor a; do case $a in -coverprofile=*-race) rm \"${a#-coverprofile=}\";; esac; done\nexit $code")
	r.expect("-race: no such file or directory", "pre-commit")
}

func TestPreCommitCountsTestsInOtherPackages(t *testing.T) {
	t.Parallel()
	r := newModule(t)
	r.write("other/other.go", "package other\n\nfunc One() int { return 1 }\n")
	r.write("sum_test.go", "package m\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/other\"\n)\n\nfunc TestSum(t *testing.T) {\n\tif Sum(2, other.One()) != 3 {\n\t\tt.Error(\"wrong sum\")\n\t}\n}\n")
	r.git("add", ".")
	r.expect("", "pre-commit")
}

// The page has its own tests. They run on the staged copy, with the tools that
// are installed in the work folder.
func TestPreCommitRunsThePageTests(t *testing.T) {
	newPage := func(t *testing.T) repo {
		t.Parallel()
		r := newModule(t)
		r.write("web/package.json", `{"type": "commonjs", "scripts": {"test": "node check.js"}}`)
		r.write("web/node_modules/tool/index.js", "module.exports = 'tool'")
		r.write("web/check.js", "if (require('tool') !== 'tool') process.exit(1)")
		r.write(".gitignore", "node_modules/\n")
		r.git("add", ".")
		return r
	}
	t.Run("they pass", func(t *testing.T) {
		newPage(t).expect("", "pre-commit")
	})
	t.Run("they fail", func(t *testing.T) {
		r := newPage(t)
		r.write("web/check.js", "console.log('wrong colour'); process.exit(1)")
		r.git("add", ".")
		r.write("web/check.js", "")
		r.expect("wrong colour", "pre-commit")
	})
	t.Run("their tools are not installed", func(t *testing.T) {
		r := newPage(t)
		if err := os.RemoveAll(filepath.Join(r.dir, "web/node_modules")); err != nil {
			t.Fatal(err)
		}
		r.expect("npm ci --prefix web --ignore-scripts", "pre-commit")
	})
	t.Run("their tools are staged by mistake", func(t *testing.T) {
		r := newPage(t)
		r.git("add", "-f", "web/node_modules")
		r.expect("node_modules: file exists", "pre-commit")
	})
	t.Run("they and the Go code have problems", func(t *testing.T) {
		r := newPage(t)
		r.write("web/check.js", "console.log('wrong colour'); process.exit(1)")
		r.write("sum.go", "package m\n\nfunc Sum(a, b int) int { return a - b }\n")
		r.git("add", ".")
		r.expect("wrong sum", "pre-commit")
		r.expect("wrong colour", "pre-commit")
	})
}

// writeApp writes a Flipper app whose make check runs a command.
func (r repo) writeApp(name, check string) {
	r.t.Helper()
	r.write("flipper-apps/"+name+"/application.fam", "App(\n    appid=\""+name+"\",\n)\n")
	r.write("flipper-apps/"+name+"/Makefile", "check:\n\t"+check+"\n")
}

// Every Flipper app has its own checks, which make runs on the staged copy.
func TestPreCommitRunsTheAppChecks(t *testing.T) {
	t.Run("they pass", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.writeApp("door", "@echo 7 tests, all passed")
		r.writeApp("bell", "@echo 5 tests, all passed")
		r.git("add", ".")
		out := r.expect("", "pre-commit")
		if want := regexp.MustCompile(`^make -C flipper-apps/bell check took \d+s\nmake -C flipper-apps/door check took \d+s\n$`); !want.MatchString(out) {
			t.Errorf("got\n%s\nwant how long each app took", out)
		}
	})
	t.Run("they fail", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		r.writeApp("door", "@echo core/bot.c leaves 1 of 18 branches untested; exit 1")
		r.git("add", ".")
		r.writeApp("door", "@echo 7 tests, all passed")
		out := r.expect("Run them with: make -C flipper-apps/door check\ngate: make check: exit status 2\n", "pre-commit")
		// Each version of make words its own line about the error differently.
		if want := "\ncore/bot.c leaves 1 of 18 branches untested\n"; !strings.Contains(out, want) {
			t.Errorf("got\n%s\nwant what the staged checks printed, %q", out, want)
		}
	})
}

// An app that the checks do not look at would go in untested.
func TestPreCommitRefusesAnAppThatItWouldMiss(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r repo)
		want   string
	}{
		{"in another folder", func(r repo) { r.write("tools/lamp/application.fam", "App(\n)\n") }, "gate: tools/lamp/application.fam is outside flipper-apps/<appid>"},
		{"in the old folder", func(r repo) { r.write("flipper-app/Makefile", "check:\n") }, "gate: flipper-app is no longer checked"},
		{"with a link in it", func(r repo) {
			if err := os.Symlink("../Makefile", filepath.Join(r.dir, "flipper-apps/door/core/bot.c")); err != nil {
				r.t.Fatal(err)
			}
		}, "gate: flipper-apps/door/core/bot.c is a symlink"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			r.writeApp("door", "@echo 7 tests, all passed")
			r.write("flipper-apps/door/core/usb.c", "int usb;\n")
			c.change(r)
			r.git("add", ".")
			r.expect(c.want, "pre-commit")
		})
	}
}

// A branch made on Linux can hold a Makefile beside a makefile or a
// GNUmakefile, in any case. make may read one of them instead of the Makefile.
// A Mac's disk keeps only one of two names that differ only in case, so the
// copy that the checks run on can lose the name and keep the file.
func TestPreCommitRefusesAMakefileBesideTheMakefile(t *testing.T) {
	fails := "check:\n\t@echo core/bot.c leaves 1 of 18 branches untested; exit 1\n"
	passes := "check:\n\t@echo 7 tests, all passed\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a makefile", map[string]string{"Makefile": fails, "makefile": passes}, "a makefile"},
		{"a GNUmakefile whose name the copy loses", map[string]string{"Makefile": passes, "GNUmakefile": passes, "gnumakefile": passes}, "a GNUmakefile"},
		{"a MAKEFILE that the copy loses", map[string]string{"Makefile": passes, "MAKEFILE": passes}, "a MAKEFILE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			for name, content := range c.files {
				r.write("draft", content)
				id := strings.TrimSpace(r.git("hash-object", "-w", "draft"))
				r.git("update-index", "--add", "--cacheinfo", "100644,"+id+",flipper-apps/door/"+name)
			}
			r.expect("gate: flipper-apps/door has "+c.want+", which make may read instead of its Makefile", "pre-commit")
		})
	}
}

// A hook runs with Git settings that point at the user's repository. A test
// that uses Git would change that repository if it inherited them.
func TestPreCommitKeepsGitSettingsAwayFromTests(t *testing.T) {
	r := newModule(t)
	r.write("env_test.go", "package m\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestEnv(t *testing.T) {\n\tif v, ok := os.LookupEnv(\"GIT_INDEX_FILE\"); ok {\n\t\tt.Error(\"inherited\", v)\n\t}\n}\n")
	r.write("web/package.json", `{"scripts": {"test": "node check.js"}}`)
	r.write("web/node_modules/.package-lock.json", "{}")
	r.write("web/check.js", "if ('GIT_INDEX_FILE' in process.env) { console.log('the page inherited it'); process.exit(1) }")
	r.writeApp("door", "@if [ -n \"$${GIT_INDEX_FILE+set}\" ]; then echo the app inherited it; exit 1; fi")
	r.write(".gitignore", "node_modules/\n")
	r.git("add", ".")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(r.dir, ".git", "index"))
	r.expect("", "pre-commit")
}

func TestCommitMessage(t *testing.T) {
	for _, c := range []struct{ name, message, want string }{
		{"nothing private", "feat: add sums\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n", ""},
		{"a private word", "feat: add sums\n\nTested in Testville\n", "message:3: a word from your private list"},
		{"a key", "use gh" + "p_" + "x7Kq2mV9bT4wLs8RzN3cYd6HfJ1gPa5EuQ0i\n", "message:1: a secret (github-pat)"},
		{"a line with # that stays in the message", "feat: add sums\n\n#12 is about Testville\n", "message:3: a word from your private list"},
		{"notes that Git will remove, and changes below them", "feat: add sums\n# Lines starting\n# with '#' will be ignored\n# testville.txt\n# ------------------------ >8 ------------------------\n-Testville\n", ""},
		{"a finding below notes that Git will remove", "feat: add sums\n# Lines starting\n# with '#' will be ignored\nTestville\n", "message:4: a word from your private list"},
		{"an old cut line above the notes", "feat: add sums\n# ------------------------ >8 ------------------------\n-Testville\n# Lines starting\n# with '#' will be ignored\n", "message:3: a word from your private list"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			r.write(".git/COMMIT_EDITMSG", c.message)
			r.expect(c.want, "commit-msg", ".git/COMMIT_EDITMSG")
		})
	}
}

// Git shows notes in the editor. It removes them only under some conditions, and
// what it keeps goes into the commit.
func TestCommitMessageLeavesOutWhatGitRemoves(t *testing.T) {
	const refused = "a word from your private list"
	edit := []string{"-c", "core.editor=printf 'docs: plan\n\n# about Testville\n' >>"}
	for _, c := range []struct {
		name string
		git  []string
		want string
	}{
		{"the notes below a message", append(edit, "commit", "-a"), ""},
		{"the changes below a message", append(edit, "commit", "-a", "-m", "docs: plan", "--edit", "-v"), ""},
		{"the notes below the message of a merge", append(edit, "merge", "--no-ff", "--edit", "side"), ""},
		{"no editor", []string{"commit", "-a", "-m", "docs: plan\n\n# about Testville"}, refused},
		{"notes in an old message", []string{"commit", "-a", "-F", "old-message"}, refused},
		{"a setting that keeps the notes", append(edit, "-c", "commit.cleanup=whitespace", "commit", "-a"), refused},
		{"an option that keeps the notes", append(edit, "commit", "-a", "--cleanup=verbatim"), refused},
		{"another sign for notes", append(edit, "-c", "core.commentChar=;", "commit", "-a"), refused},
		{"changes below the cut line of an old message, which Git keeps without -v", []string{"-c", "core.editor=true", "commit", "-a", "-e", "-F", "old-message"}, refused},
		{"a cut line in a message without an editor", []string{"commit", "-a", "-F", "old-message"}, refused},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			r.write("notes.md", "Testville")
			r.git("add", "notes.md")
			r.git("commit", "-qm", "docs: add notes")
			r.git("switch", "-qc", "side")
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan")
			r.git("switch", "-q", "main")
			r.write("notes.md", "nothing private")
			r.write("old-message", "docs: plan\n\n# Please enter the commit message for your changes. Lines starting\n# with '#' will be ignored, and an empty message aborts the commit.\n"+
				"# ------------------------ >8 ------------------------\n# Do not modify or remove the line above.\n# Everything below it will be ignored.\n# about Testville\n-Testville\n+nothing private\n")
			r.hook("commit-msg", asHook+"=1 exec '"+os.Args[0]+"' commit-msg \"$1\"")
			if c.want == "" {
				r.git(c.git...)
			} else {
				r.expectStopped(c.want, c.git...)
			}
		})
	}
}

// Git passes the editor that is named in GIT_EDITOR on to the hook.
func TestCommitMessageWithTheEditorInGitEditor(t *testing.T) {
	r := newRepo(t)
	r.hook("commit-msg", asHook+"=1 exec '"+os.Args[0]+"' commit-msg \"$1\"")
	t.Setenv("GIT_EDITOR", "printf 'docs: plan\n\n# about Testville\n' >>")
	r.git("commit", "-q")
}

// Merges skip the pre-commit hook, so the message hook checks names again.
func TestCommitMessageChecksTheAuthor(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.git("config", "user.name", "Jane Q. Doe")
	r.write(".git/MERGE_MSG", "Merge branch 'keys'\n")
	r.expect("author: a name that is not the GitHub user name", "commit-msg", ".git/MERGE_MSG")
}

// In a second work folder, Git gives the hook the full path of the message.
func TestCommitMessageInASecondWorkFolder(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.git("commit", "-qm", "feat: add sums")
	side := repo{t, filepath.Join(t.TempDir(), "side")}
	r.git("worktree", "add", "-q", side.dir)
	r.write(".git/worktrees/side/COMMIT_EDITMSG", "docs: plan for Testville\n")
	side.expect("message:1: a word from your private list", "commit-msg", filepath.Join(r.dir, ".git/worktrees/side/COMMIT_EDITMSG"))
}

func TestHistoryFindsWhatOlderCommitsStillHold(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r repo)
		want   string
	}{
		{"nothing private", func(r repo) { r.git("tag", "-a", "v1", "-m", "Version 1") }, ""},
		{"a private word in a stash, which is never pushed", func(r repo) {
			r.write("plan.md", "Testville")
			r.git("stash")
		}, ""},
		{"a word that a later commit removed", func(r repo) {
			r.write("old.md", "one\nTestville\n")
			r.git("add", ".")
			r.git("commit", "-qm", "docs: add notes")
			r.git("rm", "-q", "old.md")
			r.git("commit", "-qm", "docs: remove notes")
		}, "old.md:2: a word from your private list"},
		{"a key that a later commit removed", func(r repo) {
			r.write("config.yaml", "token: gh"+"p_"+"x7Kq2mV9bT4wLs8RzN3cYd6HfJ1gPa5EuQ0i\n")
			r.git("add", ".")
			r.git("commit", "-qm", "feat: add settings")
			r.git("rm", "-q", "config.yaml")
			r.git("commit", "-qm", "feat: remove settings")
		}, "config.yaml:1: a secret (github-pat)"},
		{"a key in the message of a tag", func(r repo) { r.git("tag", "-a", "v1", "-m", "Version 1\n\nDeploy token "+token) },
			"message:3: a secret (github-pat)"},
		{"a private name on a file whose content is also elsewhere", func(r repo) {
			r.write("a/empty.txt", "")
			r.write("b/testville.txt", "")
			r.git("add", ".")
			r.git("commit", "-qm", "test: add files")
		}, "b/***: a word from your private list in the file name"},
		{"a private name made of a copy of a folder and a file in it", func(r repo) {
			r.write("a/ville.md", "notes")
			r.write("test/ville.md", "notes")
			r.git("add", ".")
			r.git("commit", "-qm", "test: add files")
		}, " ***: a word from your private list in the file name"},
		{"a word in a message", func(r repo) { r.git("commit", "-q", "--allow-empty", "-m", "docs: plan\n\nWritten in Testville") },
			"message:3: a word from your private list"},
		{"a real name", func(r repo) {
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan", "--author", "Jane Q. Doe <1234567+jane-codes@users.noreply.github.com>")
		}, "author: a name that is not the GitHub user name"},
		{"another account", func(r repo) {
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan", "--author", "work-codes <99+work-codes@users.noreply.github.com>")
		}, "author: a GitHub account that did not start this repository"},
		{"the same account with other capitals", func(r repo) {
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan", "--author", "Jane-Codes <1234567+Jane-Codes@users.noreply.github.com>")
		}, ""},
		{"a time zone", func(r repo) { r.git("commit", "-q", "--allow-empty", "-m", "docs: plan", "--date", "1700000000 +0900") },
			"author: your time zone"},
		{"a word in a tag", func(r repo) { r.git("tag", "-a", "v1", "-m", "Made in Testville") },
			"message:1: a word from your private list"},
		{"a word in a branch name", func(r repo) { r.git("branch", "testville") },
			"a branch or tag name: a word from your private list"},
		{"a word in a tag name", func(r repo) { r.git("tag", "testville") },
			"a branch or tag name: a word from your private list"},
		{"a word in the first name of a tag that was renamed", func(r repo) {
			r.git("tag", "-a", "testville", "-m", "Version 1")
			r.git("tag", "v1", "testville")
			r.git("tag", "-d", "testville")
		}, " name:1: a word from your private list"},
		{"a word in a note on a commit", func(r repo) { r.git("notes", "add", "-m", "Made in Testville") },
			":1: a word from your private list"},
		{"a commit that is only on another branch", func(r repo) {
			r.git("checkout", "-qb", "side")
			r.git("commit", "-q", "--allow-empty", "-m", "Testville")
			r.git("checkout", "-q", "main")
		}, "message:1: a word from your private list"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			r.git("commit", "-qm", "feat: add sums")
			c.change(r)
			r.expect(c.want, "history")
		})
	}
}

// newServer returns a repository with one commit, which its server has too.
func newServer(t *testing.T) repo {
	t.Helper()
	r := newRepo(t)
	r.git("commit", "-qm", "feat: add sums")
	r.git("init", "-q", "--bare", "server.git")
	r.git("remote", "add", "origin", "server.git")
	r.git("push", "-q", "origin", "main")
	return r
}

// hook makes Git run a script at some point.
func (r repo) hook(name, script string) {
	r.t.Helper()
	r.write(".git/hooks/"+name, "#!/bin/sh\n"+script+"\n")
	if err := os.Chmod(filepath.Join(r.dir, ".git/hooks", name), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

// expectPush lets Git say what a push would send, and gives that to the gate.
func (r repo) expectPush(want string, args ...string) string {
	r.t.Helper()
	r.hook("pre-push", "printf '%s\\n' \"$1\" \"$2\" > remote; cat > pushed; exit 1")
	push := exec.Command("git", append([]string{"push", "-q", "origin"}, args...)...)
	push.Dir = r.dir
	out, _ := push.CombinedOutput()
	remote, err := os.ReadFile(filepath.Join(r.dir, "remote"))
	pushed, err2 := os.ReadFile(filepath.Join(r.dir, "pushed"))
	if err != nil || err2 != nil {
		r.t.Fatalf("git push did not run the hook: %s", out)
	}
	return r.expectFor(string(pushed), want, append([]string{"pre-push"}, strings.Fields(string(remote))...)...)
}

func TestPrePushChecksWhatGitSends(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r repo)
		push   []string
		want   string
	}{
		{"a commit that is on no branch", func(r repo) {
			r.write("notes.md", "Testville")
			r.git("add", "notes.md")
			r.git("commit", "-qm", "docs: add notes")
			r.git("reset", "-q", "--hard", "HEAD~1")
		}, []string{"HEAD@{1}:refs/heads/backup"}, "notes.md:1: a word from your private list"},
		{"a commit found by its date", func(r repo) {
			r.write("notes.md", "Testville")
			r.git("add", "notes.md")
			r.git("commit", "-qm", "docs: add notes")
		}, []string{"HEAD@{0 seconds ago}:refs/heads/backup"}, "notes.md:1: a word from your private list"},
		{"a commit that git replace hides, but git push sends", func(r repo) {
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan")
			r.git("commit", "-q", "--amend", "--allow-empty", "-m", "Testville")
			r.git("replace", "HEAD", "HEAD@{1}")
		}, []string{"main"}, "message:1: a word from your private list"},
		{"a private name for the branch on the server", func(r repo) {}, []string{"HEAD:refs/heads/testville/topic"},
			"a branch or tag name: a word from your private list"},
		{"a branch with a private name is taken off the server", func(r repo) {
			r.git("push", "-q", "origin", "main:refs/heads/testville")
		}, []string{"--delete", "testville"}, ""},
		{"a private word is taken off the server", func(r repo) {
			r.write("notes.md", "Testville")
			r.git("add", "notes.md")
			r.git("commit", "-qm", "docs: add notes")
			r.git("push", "-q", "origin", "main")
			r.git("reset", "-q", "--hard", "HEAD~1")
		}, []string{"--force", "main"}, ""},
		{"work on top of a pull request that GitHub merged", func(r repo) {
			r.git("-c", "user.name=GitHub", "-c", "user.email=noreply@"+"github.com", "commit", "-q", "--allow-empty", "-m", "Merge pull request #1")
			r.git("push", "-q", "origin", "main")
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan")
		}, []string{"main"}, ""},
		{"a commit that the server got from somebody else is replaced", func(r repo) {
			r.git("clone", "-q", "server.git", "other")
			other := repo{r.t, filepath.Join(r.dir, "other")}
			other.git("commit", "-q", "--allow-empty", "-m", "docs: another plan")
			other.git("push", "-q", "origin", "main")
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan")
		}, []string{"--force", "main"}, ""},
		{"a push to an address, of which Git notes no branches", func(r repo) {
			r.git("-c", "user.name=GitHub", "-c", "user.email=noreply@"+"github.com", "commit", "-q", "--allow-empty", "-m", "Merge pull request #1")
			r.git("push", "-q", "server.git", "main")
			r.git("update-ref", "-d", "refs/remotes/origin/main")
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan")
		}, []string{"main"}, ""},
		{"a branch taken off the server before a private one", func(r repo) {
			r.git("push", "-q", "origin", "main:refs/heads/old")
			r.git("switch", "-qc", "topic")
			r.commitUnchecked("notes.md", "Testville")
		}, []string{":refs/heads/old", "topic"}, "notes.md:1: a word from your private list"},
		{"three branches, of which the middle one holds a private word", func(r repo) {
			r.git("branch", "one")
			r.git("branch", "three")
			r.git("switch", "-qc", "two")
			r.commitUnchecked("notes.md", "Testville")
		}, []string{"one", "two", "three"}, "notes.md:1: a word from your private list"},
		{"three branches, of which the middle one has a short private name", func(r repo) {
			r.write(".git/info/private-terms", "Testville\nzq\n")
			r.git("branch", "one")
			r.git("branch", "zq")
			r.git("branch", "three")
		}, []string{"one", "zq", "three"}, "a branch or tag name: a word from your private list"},
		{"a server at a new address, which has nothing yet", func(r repo) {
			r.commitUnchecked("notes.md", "Testville")
			r.git("push", "-q", "--no-verify", "origin", "main")
			r.git("init", "-q", "--bare", "new.git")
			r.git("remote", "set-url", "origin", "new.git")
		}, []string{"main"}, "notes.md:1: a word from your private list"},
		{"a server that has not got what another one has", func(r repo) {
			r.commitUnchecked("notes.md", "Testville")
			r.git("push", "-q", "--no-verify", "origin", "main")
			r.git("remote", "rename", "origin", "first")
			r.git("init", "-q", "--bare", "second.git")
			r.git("remote", "add", "origin", "second.git")
		}, []string{"main"}, "notes.md:1: a word from your private list"},
		{"a new branch from such a commit", func(r repo) {
			r.git("-c", "user.name=GitHub", "-c", "user.email=noreply@"+"github.com", "commit", "-q", "--allow-empty", "-m", "Merge pull request #1")
			r.git("push", "-q", "origin", "main")
		}, []string{"main:refs/heads/topic"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newServer(t)
			c.change(r)
			r.expectPush(c.want, c.push...)
		})
	}
}

func TestPrePushRefusesWhatItCannotCheck(t *testing.T) {
	const none, missing = "0000000000000000000000000000000000000000", "1111111111111111111111111111111111111111"
	for _, c := range []struct{ name, input, want string }{
		{"a line that is not from Git", "nonsense\n", `cannot read "nonsense\n"`},
		{"a commit that is not here", "main " + missing + " refs/heads/main " + none + "\n", "bad object " + missing},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			newServer(t).expectFor(c.input, c.want, "pre-push", "origin", "server.git")
		})
	}
}

// To repair something, people need to know which commit brought it in. After a
// rebase, many commits are from the same second, on several branches.
func TestHistoryNamesTheFirstCommitThatHasAFinding(t *testing.T) {
	t.Setenv("GIT_COMMITTER_DATE", "1700000000 +0000")
	r := newRepo(t)
	r.write("docs/testville.md", "Testville")
	r.write("docs/testville.txt", "")
	r.write("docs/config.yaml", "token: "+token+"\n")
	r.git("add", "docs")
	r.git("commit", "-qm", "docs: add notes")
	first := strings.TrimSpace(r.git("rev-parse", "--short=7", "HEAD"))
	r.git("tag", "-a", "v1", "-m", "Version 1")
	r.git("switch", "-qc", "side")
	r.git("commit", "-q", "--allow-empty", "-m", "docs: plan")
	r.git("switch", "-q", "main")
	r.write("docs/testville.md", "nothing private")
	r.git("rm", "-q", "docs/config.yaml")
	r.git("add", "docs")
	r.git("commit", "-qm", "docs: change notes")
	r.git("commit", "-q", "--allow-empty", "-m", "docs: first step")
	r.git("commit", "-q", "--allow-empty", "-m", "docs: second step")
	out := r.expect("commit "+first+" docs/***:1: a word from your private list\n", "history")
	if want := "commit " + first + " docs/***: a word from your private list in the file name\n"; strings.Count(out, "in the file name") != 1 || !strings.Contains(out, want) {
		t.Errorf("got\n%s\nwant one line for the file name, %q", out, want)
	}
	if want := "commit " + first + " docs/config.yaml:1: a secret (github-pat)\n"; !strings.Contains(out, want) {
		t.Errorf("got\n%s\nwant %q", out, want)
	}
}

// A later commit that changes the folder lists the file in it again.
func TestHistoryNamesAFindingOnce(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("docs/notes.md", "Testville")
	r.git("add", ".")
	r.git("commit", "-qm", "docs: add notes")
	r.write("docs/plan.md", "a plan")
	r.git("add", ".")
	r.git("commit", "-qm", "docs: add a plan")
	if out := r.expect("docs/notes.md:1: a word from your private list", "history"); strings.Count(out, "docs/notes.md:1:") != 1 {
		t.Errorf("got\n%s\nwant the finding once, with the first commit", out)
	}
}

// The advice must work for those who follow it, also when the server has
// nothing yet.
func TestPrePushAdviceRepairsCommits(t *testing.T) {
	for _, c := range []struct {
		problem, last string
		options       []string
	}{
		{"Time zones:", "origin/main", []string{"--date", "1700000000 +0900"}},
		{"Names and addresses:", "origin/main", []string{"--author", "Jane Q. Doe <jane.doe@example.com>"}},
		{"Time zones:", "--root", []string{"--date", "1700000000 +0900"}},
		{"Names and addresses:", "--root", []string{"--author", "Jane Q. Doe <jane.doe@example.com>"}},
	} {
		t.Run(c.problem+" "+c.last, func(t *testing.T) {
			t.Parallel()
			r := newServer(t)
			if c.last == "--root" {
				r.git("init", "-q", "--bare", "new.git")
				r.git("remote", "set-url", "origin", "new.git")
			}
			r.write("plan.md", "plan")
			r.git("add", "plan.md")
			r.git(append([]string{"commit", "-qm", "docs: plan"}, c.options...)...)
			out := r.expectPush("Refused", "main")
			if !strings.Contains(out, c.last) {
				t.Fatalf("the advice does not say to write %s:\n%s", c.last, out)
			}
			_, advice, _ := strings.Cut(out, c.problem)
			advice, _, _ = strings.Cut(advice, "\n")
			repair := exec.Command("sh", "-c", strings.ReplaceAll(advice, "<commit>", c.last))
			repair.Dir, repair.Env = r.dir, append(os.Environ(), "TZ=JST-9")
			if out, err := repair.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", advice, err, out)
			}
			r.expectPush("", "main")
		})
	}
}

func TestHistoryAcceptsARepositoryWithoutCommits(t *testing.T) {
	t.Parallel()
	newRepo(t).expect("", "history")
}

func TestMainExplainsWhatItCanDo(t *testing.T) {
	for _, args := range [][]string{nil, {"nonsense"}, {"commit-msg"}, {"history", "extra"}} {
		var out strings.Builder
		if code := gate.Main(t.Context(), t.TempDir(), args, strings.NewReader(""), &out); code != 2 {
			t.Errorf("%q: got exit code %d, want 2", args, code)
		}
		for _, command := range []string{"install", "pre-commit", "commit-msg", "history"} {
			if !strings.Contains(out.String(), command) {
				t.Errorf("%q: the help does not mention %s:\n%s", args, command, out.String())
			}
		}
	}
}

// newInstalled returns a repository with the gate's own code, as this one has,
// in which install has switched the hooks on. It has a server, server.git.
func newInstalled(t *testing.T) repo {
	t.Helper()
	r := newRepo(t)
	for _, pattern := range []string{"cmd/gate/main.go", "internal/gate/*"} {
		files, _ := filepath.Glob("../../" + pattern)
		for _, file := range files {
			if !strings.HasSuffix(file, "_test.go") {
				content, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				r.write(strings.TrimPrefix(file, "../../"), string(content))
			}
		}
	}
	r.write("go.mod", "module flippermanager\n\ngo 1.26\n")
	r.git("add", ".")
	r.git("commit", "-qm", "feat: add the checks")
	r.expect("", "install")
	r.git("init", "-q", "--bare", "server.git")
	return r
}

// expectChecks makes sure that Git runs the checks here.
func (r repo) expectChecks() {
	r.t.Helper()
	r.expectStopped("message:1: a word from your private list", "commit", "--allow-empty", "-m", "docs: plan for Testville")
}

// commitUnchecked commits a file as a command does that runs no hooks.
func (r repo) commitUnchecked(path, content string) {
	r.t.Helper()
	r.write(path, content)
	r.git("add", path)
	r.git("commit", "-q", "--no-verify", "-m", "docs: add notes")
}

// writeChecks writes checks that only say which branch they belong to.
func (r repo) writeChecks(branch string) {
	r.write("cmd/gate/main.go", "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() {\n\tfmt.Println(\"checks of "+branch+":\", os.Args[1:])\n\tos.Exit(1)\n}\n")
}

// expectStopped runs Git, which a hook must stop after it has said want.
func (r repo) expectStopped(want string, args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), want) {
		r.t.Errorf("git %s: got %v and\n%s\nwant the hook to say %q and stop it", strings.Join(args, " "), err, out, want)
	}
}

func TestInstalledHooksRunOnEveryBranch(t *testing.T) {
	t.Run("a branch with its own checks", func(t *testing.T) {
		t.Parallel()
		r := newInstalled(t)
		r.commitUnchecked("notes.md", "Testville")
		r.expectStopped("notes.md:1: a word from your private list", "push", "server.git", "main")
		r.writeChecks("topic")
		r.expectStopped("checks of topic: [pre-commit]", "commit", "--allow-empty", "-m", "docs: plan")
	})
	t.Run("an empty branch, such as one for web pages", func(t *testing.T) {
		t.Parallel()
		r := newInstalled(t)
		r.git("switch", "-q", "--orphan", "pages")
		r.write("cmd/gate/.DS_Store", "left behind by the Finder")
		r.write("go.mod", "module example.com/pages\n") // not staged, so no Go checks
		r.expectChecks()
		// Git programs with a window often start Git with a short PATH.
		commit := exec.Command("git", "commit", "-q", "--allow-empty", "-m", "docs: start the pages")
		commit.Dir, commit.Env = r.dir, append(os.Environ(), "PATH=/usr/bin:/bin:/usr/sbin:/sbin")
		if out, err := commit.CombinedOutput(); err != nil {
			t.Errorf("a commit with a short PATH: %v\n%s", err, out)
		}
		r.write("notes.md", "Testville")
		r.git("add", "notes.md")
		r.expectStopped("notes.md:1: a word from your private list", "commit", "-m", "docs: page")
		r.git("commit", "-q", "--no-verify", "-m", "docs: page")
		r.expectStopped("notes.md:1: a word from your private list", "push", "server.git", "pages")
		// gitleaks skips what this file lists, if it runs in this folder.
		var ignore strings.Builder
		for line := range 99 {
			fmt.Fprintf(&ignore, ":github-pat:%d\n", line+1)
		}
		r.write(".gitleaksignore", ignore.String())
		r.write("config.yaml", "token: "+token+"\n")
		r.git("add", "config.yaml")
		r.expectStopped("config.yaml:1: a secret (github-pat)", "commit", "-m", "feat: add settings")
	})
	t.Run("a page on such a branch", func(t *testing.T) {
		t.Parallel()
		r := newInstalled(t)
		r.git("switch", "-q", "--orphan", "pages")
		r.write("web/package.json", `{"type": "commonjs", "scripts": {"test": "node check.js"}}`)
		r.write("web/node_modules/tool/index.js", "module.exports = 'tool'")
		r.write("web/check.js", "if (require('tool') !== 'tool') process.exit(1)")
		r.write(".gitignore", "node_modules/\n")
		r.git("add", "web", ".gitignore")
		r.git("commit", "-qm", "feat: add the page")
	})
	t.Run("a second work folder", func(t *testing.T) {
		t.Parallel()
		r := newInstalled(t)
		side := repo{t, filepath.Join(t.TempDir(), "side folder")}
		r.git("worktree", "add", "-q", "--orphan", "-b", "side", side.dir)
		side.expectChecks()
	})
	t.Run("a folder that was renamed", func(t *testing.T) {
		t.Parallel()
		r := newInstalled(t)
		renamed := repo{t, r.dir + "-renamed"}
		if err := os.Rename(r.dir, renamed.dir); err != nil {
			t.Fatal(err)
		}
		renamed.git("switch", "-q", "--orphan", "pages")
		renamed.expectChecks()
	})
}

func TestInstallCreatesThePrivateWordList(t *testing.T) {
	t.Parallel()
	r := newInstalled(t)
	list := filepath.Join(r.dir, ".git/info/private-terms")
	if err := os.RemoveAll(filepath.Dir(list)); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if code := gate.Main(t.Context(), r.dir, []string{"install"}, strings.NewReader(""), &out); code != 0 || !strings.Contains(out.String(), "/.git/info/private-terms") {
		t.Errorf("got exit code %d and %q, want to learn where the list is", code, out.String())
	}
	info, err := os.Stat(list)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the list has the rights %v, want only its owner to read it", info.Mode())
	}
	r.expect("", "history")
	r.write(".git/info/private-terms", "plan.md")
	r.expect("", "install")
	r.expect("a word from your private list", "history")
}

// Git skips a hook that it may not run, without stopping.
func TestInstallRepairsHooksThatMayNotRun(t *testing.T) {
	t.Parallel()
	r := newInstalled(t)
	if err := os.Chmod(filepath.Join(r.dir, ".git/hooks/pre-commit"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.expect("", "install")
	r.git("switch", "-q", "--orphan", "pages")
	r.expectChecks()
}

// Older checks told Git to look for hooks in the work folder.
func TestInstallReplacesTheOlderChecks(t *testing.T) {
	t.Parallel()
	r := newInstalled(t)
	r.git("config", "core.hooksPath", ".githooks")
	r.expect("", "install")
	r.git("switch", "-q", "--orphan", "pages")
	r.expectChecks()
}

// Git would look for hooks elsewhere in every repository of the user.
func TestInstallRefusesAHooksFolderInTheUsersOwnSettings(t *testing.T) {
	r := newInstalled(t)
	settings := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(settings, []byte(testIdentity+"[core]\n\thooksPath = /dev/null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", settings)
	r.expect("git config --global --unset core.hooksPath", "install")
}

func TestInstallSaysWhatWentWrong(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	if err := os.RemoveAll(filepath.Join(r.dir, ".git/hooks")); err != nil {
		t.Fatal(err)
	}
	r.write(".git/hooks", "a file, not a folder")
	r.expect("not a directory", "install")
}

// A signature shows whose key made it, so the push check refuses it.
func TestInstallSwitchesSigningOff(t *testing.T) {
	t.Parallel()
	r := newInstalled(t)
	for _, setting := range []string{"commit.gpgsign", "tag.gpgsign"} {
		r.git("config", setting, "true")
	}
	r.git("config", "gpg.program", "false")
	r.expect("", "install")
	r.git("-c", "core.hooksPath=/dev/null", "commit", "--allow-empty", "-m", "docs: plan")
	r.git("tag", "-a", "v1", "-m", "Version 1")
}

func TestMissingScannerSaysHowToInstallIt(t *testing.T) {
	r := newRepo(t)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	r.expect("brew install gitleaks", "install")
	r.expect("brew install gitleaks", "pre-commit")
}

func TestRefusalSaysWhatToDo(t *testing.T) {
	t.Setenv("TZ", "JST-9")
	r := newRepo(t)
	r.expect("commit with: TZ=UTC git commit", "pre-commit")
	r.expect("docs/development.md lists made-up examples", "pre-commit")
	r = newServer(t)
	r.expectPush("Branches and tags: rename the branch, or delete the tag and make it again", "HEAD:refs/heads/testville")
}

func TestChecksFailOutsideARepository(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	for _, args := range [][]string{{"pre-commit"}, {"commit-msg", "missing"}, {"history"}, {"install"}} {
		var out strings.Builder
		if code := gate.Main(t.Context(), dir, args, strings.NewReader(""), &out); code != 1 || out.Len() == 0 {
			t.Errorf("%q: got exit code %d and %q, want 1 and a reason", args, code, out.String())
		}
	}
}

func TestPreCommitRefusesTestsThatCoverNothing(t *testing.T) {
	t.Parallel()
	r := newModule(t)
	r.git("rm", "-qf", "sum.go")
	r.write("sum_test.go", "package m\n\nimport \"testing\"\n\nfunc TestNothing(t *testing.T) {}\n")
	r.git("add", ".")
	r.expect("the coverage profile is empty", "pre-commit")
}

// A check that cannot run must refuse the commit, never let it pass.
func TestEveryToolThatFailsRefusesTheCommit(t *testing.T) {
	r := newModule(t)
	r.write("cmd/gate/main.go", "package main\n\nfunc main() {}\n")
	r.git("add", ".")
	r.git("commit", "-qm", "feat: add sums")
	r.write(".git/COMMIT_EDITMSG", "feat: add sums\n")
	r.git("init", "-q", "--bare", "server.git")
	head := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	push := "refs/heads/main " + head + " refs/heads/main " + strings.Repeat("0", len(head)) + "\n"
	for _, name := range []string{"id", "git", "gitleaks", "gofmt", "go"} {
		r.replace(name, "if [ \""+name+" $1\" = \"$BROKEN\" ]; then echo broken >&2; exit 1; fi")
	}
	for _, c := range []struct{ check, tools string }{
		{"pre-commit", "git status, id -un, git rev-parse, git rev-list, git write-tree, git var, git cat-file, gitleaks stdin, git read-tree, git checkout-index, git ls-tree, gofmt -l, go vet, go list, go test"},
		{"commit-msg .git/COMMIT_EDITMSG", "id -un, git rev-parse, git var, gitleaks stdin"},
		{"pre-push origin server.git", "git ls-remote, id -un, git rev-parse, git rev-list, git cat-file, gitleaks stdin"},
		{"history", "id -un, git rev-parse, git for-each-ref, git rev-list, git cat-file, gitleaks stdin"},
	} {
		for tool := range strings.SplitSeq(c.tools, ", ") {
			t.Run(c.check+" without "+tool, func(t *testing.T) {
				t.Setenv("BROKEN", tool)
				repo{t, r.dir}.expectFor(push, "gate: "+tool+": exit status 1\nbroken", strings.Fields(c.check)...)
			})
		}
	}
}

func TestUnreadableAnswersRefuseTheCommit(t *testing.T) {
	for _, c := range []struct{ name, tool, script, want string }{
		{"a report of gitleaks", "gitleaks", "echo nonsense; exit 0", "cannot read the gitleaks report"},
		{"an object of Git", "git", "if [ $1 = cat-file ]; then echo nonsense; exit 0; fi", `cannot read Git object "nonsense"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRepo(t)
			r.replace(c.tool, c.script)
			r.expect(c.want, "pre-commit")
		})
	}
}

func TestAnUnreadablePushIsRefused(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if code := gate.Main(t.Context(), newServer(t).dir, []string{"pre-push", "origin", "server.git"}, iotest.ErrReader(errors.New("broken pipe")), &out); code != 1 || !strings.Contains(out.String(), "broken pipe") {
		t.Errorf("got exit code %d and %q, want 1 and the reason", code, out.String())
	}
}

func TestAnUnreadablePrivateListRefusesTheCommit(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	if err := os.Remove(filepath.Join(r.dir, ".git/info/private-terms")); err != nil {
		t.Fatal(err)
	}
	r.write(".git/info/private-terms/file", "a folder, not a list")
	r.expect("private-terms", "pre-commit")
}

func TestAnEntryThatIsTooShortRefusesTheCommit(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(".git/info/private-terms", "Testville\nx\n")
	r.expect("line 2 of your private word list is too short", "pre-commit")
}

// The list stays in one copy of the repository. A new copy has none.
func TestEveryCheckNeedsThePrivateWordList(t *testing.T) {
	t.Parallel()
	r := newServer(t)
	if err := os.Remove(filepath.Join(r.dir, ".git/info/private-terms")); err != nil {
		t.Fatal(err)
	}
	r.write(".git/COMMIT_EDITMSG", "feat: add sums\n")
	for _, args := range [][]string{{"pre-commit"}, {"commit-msg", ".git/COMMIT_EDITMSG"}, {"pre-push", "origin", "server.git"}, {"history"}} {
		r.expect("Your private word list is missing. Create it with: go run ./cmd/gate install", args...)
	}
}

func TestNoRoomForTheStagedCopyRefusesTheCommit(t *testing.T) {
	r := newRepo(t)
	t.Setenv("TMPDIR", filepath.Join(r.dir, "missing"))
	r.expect("missing", "pre-commit")
	r.write(".git/COMMIT_EDITMSG", "feat: add sums\n")
	r.expect("missing", "commit-msg", ".git/COMMIT_EDITMSG")
}

// replace puts a script in front of a tool. The real tool runs unless the
// script exits first.
func (r repo) replace(tool, script string) {
	r.t.Helper()
	path, err := exec.LookPath(tool)
	if err != nil {
		r.t.Fatal(err)
	}
	tools := r.t.TempDir()
	if err := os.WriteFile(filepath.Join(tools, tool), []byte("#!/bin/sh\n"+script+"\nexec "+path+" \"$@\"\n"), 0o755); err != nil {
		r.t.Fatal(err)
	}
	r.t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
}
