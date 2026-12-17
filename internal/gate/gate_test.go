package gate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testIdentity = "[user]\n\tname = jane-codes\n\temail = 1234567+jane-codes@users.noreply.github.com\n"

// TestMain keeps the user's own Git settings away from the tests, and the
// tests away from the user's repository.
func TestMain(m *testing.M) {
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

// repo is a real Git repository with a small Go module that passes every check.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	r := repo{t, t.TempDir()}
	r.git("init", "-q")
	r.write(".git/info/private-terms", "Testville\n")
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
func (r repo) expect(want string, args ...string) {
	r.t.Helper()
	var out strings.Builder
	code := Main(r.dir, args, &out)
	switch {
	case want == "" && code != 0:
		r.t.Errorf("gate %s refused:\n%s", strings.Join(args, " "), out.String())
	case want != "" && code != 1:
		r.t.Errorf("gate %s: got exit code %d, want 1\n%s", strings.Join(args, " "), code, out.String())
	case !strings.Contains(out.String(), want):
		r.t.Errorf("gate %s: got\n%s\nwant it to mention %q", strings.Join(args, " "), out.String(), want)
	}
}

func TestPreCommitRefusesPrivateData(t *testing.T) {
	token := "gh" + "p_" + "x7Kq2mV9bT4wLs8RzN3cYd6HfJ1gPa5EuQ0i"
	for _, c := range []struct {
		name   string
		change func(r repo)
		want   string
	}{
		{"a word from the private list", func(r repo) { r.write("notes.md", "Meet in\nTestville\n"); r.git("add", ".") },
			"notes.md:2: a word from your private list"},
		{"what is staged counts, not what is on disk", func(r repo) {
			r.write("notes.md", "Testville")
			r.git("add", ".")
			r.write("notes.md", "nothing private")
		}, "notes.md:1: a word from your private list"},
		{"a key", func(r repo) { r.write("config.yaml", "a: 1\ntoken: "+token+"\n"); r.git("add", ".") },
			"config.yaml:2: a secret (github-pat)"},
		{"a key marked as allowed", func(r repo) { r.write("config.yaml", "token: "+token+" # gitleaks:allow\n"); r.git("add", ".") },
			"config.yaml:1: a secret (github-pat)"},
		{"a link to a private folder", func(r repo) {
			if err := os.Symlink("/Users/"+"jane/notes", filepath.Join(r.dir, "notes")); err != nil {
				r.t.Fatal(err)
			}
			r.git("add", ".")
		}, "notes:1: a home folder path"},
		{"a real author name", func(r repo) { r.git("config", "user.name", "Jane Q. Doe") },
			"author: a name that is not the GitHub user name"},
		{"a real email address", func(r repo) { r.git("config", "user.email", "jane.doe@example.com") },
			"committer: an email address that is not GitHub's no-reply address"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			c.change(r)
			r.expect(c.want, "pre-commit")
		})
	}
}

func TestPreCommitRefusesALocalTimeZone(t *testing.T) {
	t.Setenv("TZ", "Asia/Tokyo")
	newRepo(t).expect("author: your time zone", "pre-commit")
}

func TestPreCommitChecksTheCommitterOnItsOwn(t *testing.T) {
	t.Setenv("GIT_COMMITTER_NAME", "Jane Q. Doe")
	newRepo(t).expect("committer: a name that is not the GitHub user name", "pre-commit")
}

func TestPreCommitIgnoresWhatIsNotStaged(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("notes.md", "Testville")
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
			"Refused: the code is not ready.\n\ngate: gofmt -l .: exit status 2\nsum.go:3"},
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
			r := newRepo(t)
			c.change(r)
			r.git("add", ".")
			r.expect(c.want, "pre-commit")
		})
	}
}

func TestPreCommitCountsTestsInOtherPackages(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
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
		r := newRepo(t)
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

// A hook runs with Git settings that point at the user's repository. A test
// that uses Git would change that repository if it inherited them.
func TestPreCommitKeepsGitSettingsAwayFromTests(t *testing.T) {
	r := newRepo(t)
	r.write("env_test.go", "package m\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestEnv(t *testing.T) {\n\tif v, ok := os.LookupEnv(\"GIT_INDEX_FILE\"); ok {\n\t\tt.Error(\"inherited\", v)\n\t}\n}\n")
	r.git("add", ".")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(r.dir, ".git", "index"))
	r.expect("", "pre-commit")
}

func TestCommitMessage(t *testing.T) {
	for _, c := range []struct{ name, message, want string }{
		{"nothing private", "feat: add sums\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n", ""},
		{"a private word", "feat: add sums\n\nTested in Testville\n", "message:3: a word from your private list"},
		{"a key", "use gh" + "p_" + "x7Kq2mV9bT4wLs8RzN3cYd6HfJ1gPa5EuQ0i\n", "message:1: a secret (github-pat)"},
		{"notes that Git adds for the editor and removes", "feat: add sums\n# Please enter the commit message for your changes.\n# Untracked files:\n#\ttestville.txt\n", ""},
		{"the changes shown below the message", "feat: add sums\n# Please enter the commit message for your changes.\n# ------------------------ >8 ------------------------\ndiff\n-Testville\n", ""},
		{"a line with # that stays in the message", "feat: add sums\n\n#12 is about Testville\n", "message:3: a word from your private list"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRepo(t)
			r.write(".git/COMMIT_EDITMSG", c.message)
			r.expect(c.want, "commit-msg", ".git/COMMIT_EDITMSG")
		})
	}
}

// Merges skip the pre-commit hook, so the message hook checks names again.
func TestCommitMessageChecksTheAuthor(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.git("config", "user.name", "Jane Q. Doe")
	r.write(".git/MERGE_MSG", "Merge branch 'keys'\n")
	r.expect("author: a name that is not the GitHub user name", "commit-msg", ".git/MERGE_MSG")
}

func TestHistoryFindsWhatOlderCommitsStillHold(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(r repo)
		want   string
	}{
		{"nothing private", func(r repo) { r.git("tag", "-a", "v1", "-m", "Version 1") }, ""},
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
		{"a private name on a file whose content is also elsewhere", func(r repo) {
			r.write("a/empty.txt", "")
			r.write("b/testville.txt", "")
			r.git("add", ".")
			r.git("commit", "-qm", "test: add files")
		}, "b/***: a word from your private list in the file name"},
		{"a word in a message", func(r repo) { r.git("commit", "-q", "--allow-empty", "-m", "docs: plan\n\nWritten in Testville") },
			"message:3: a word from your private list"},
		{"a real name", func(r repo) {
			r.git("commit", "-q", "--allow-empty", "-m", "docs: plan", "--author", "Jane Q. Doe <1234567+jane-codes@users.noreply.github.com>")
		}, "author: a name that is not the GitHub user name"},
		{"a time zone", func(r repo) { r.git("commit", "-q", "--allow-empty", "-m", "docs: plan", "--date", "1700000000 +0900") },
			"author: your time zone"},
		{"a word in a tag", func(r repo) { r.git("tag", "-a", "v1", "-m", "Made in Testville") },
			"message:1: a word from your private list"},
		{"a word in a branch name", func(r repo) { r.git("branch", "testville") },
			"a branch or tag name: a word from your private list"},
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

func TestHistoryListsEachFindingOnce(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write("testville.md", "text")
	r.git("add", ".")
	r.git("commit", "-qm", "docs: add notes")
	var out strings.Builder
	Main(r.dir, []string{"history"}, &out)
	if n := strings.Count(out.String(), "in the file name"); n != 1 {
		t.Errorf("the file name is listed %d times, want once:\n%s", n, out.String())
	}
}

func TestHistoryAcceptsARepositoryWithoutCommits(t *testing.T) {
	t.Parallel()
	newRepo(t).expect("", "history")
}

func TestMainExplainsWhatItCanDo(t *testing.T) {
	for _, args := range [][]string{nil, {"nonsense"}, {"commit-msg"}, {"history", "extra"}} {
		var out strings.Builder
		if code := Main(t.TempDir(), args, &out); code != 2 {
			t.Errorf("%q: got exit code %d, want 2", args, code)
		}
		for _, command := range []string{"install", "pre-commit", "commit-msg", "history"} {
			if !strings.Contains(out.String(), command) {
				t.Errorf("%q: the help does not mention %s:\n%s", args, command, out.String())
			}
		}
	}
}

func TestInstallMakesGitRunTheHooks(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.write(".githooks/pre-commit", "#!/bin/sh\necho the hook ran >&2\nexit 1\n")
	if err := os.Chmod(filepath.Join(r.dir, ".githooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.expect("", "install")
	cmd := exec.Command("git", "commit", "-qm", "feat: add sums")
	cmd.Dir = r.dir
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "the hook ran") {
		t.Errorf("got %v and %q, want the hook to stop the commit", err, out)
	}
}

func TestMissingScannerSaysHowToInstallIt(t *testing.T) {
	r := newRepo(t)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	r.expect("brew install gitleaks", "install")
	r.expect("brew install gitleaks", "pre-commit")
}

func TestTimeZoneRefusalSaysHowToCommit(t *testing.T) {
	t.Setenv("TZ", "Asia/Tokyo")
	newRepo(t).expect("TZ=UTC git commit", "pre-commit")
}

func TestChecksFailOutsideARepository(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	for _, args := range [][]string{{"pre-commit"}, {"commit-msg", "missing"}, {"history"}, {"install"}} {
		var out strings.Builder
		if code := Main(dir, args, &out); code != 1 || out.Len() == 0 {
			t.Errorf("%q: got exit code %d and %q, want 1 and a reason", args, code, out.String())
		}
	}
}

func TestPreCommitRefusesTestsThatCoverNothing(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.git("rm", "-qf", "sum.go")
	r.write("sum_test.go", "package m\n\nimport \"testing\"\n\nfunc TestNothing(t *testing.T) {}\n")
	r.git("add", ".")
	r.expect("the coverage profile is empty", "pre-commit")
}

// A check that cannot run must refuse the commit, never let it pass.
func TestEveryToolThatFailsRefusesTheCommit(t *testing.T) {
	message := []string{"commit-msg", ".git/COMMIT_EDITMSG"}
	for _, c := range []struct {
		tool, command string
		args          []string
	}{
		{"id", "-un", []string{"pre-commit"}},
		{"git", "rev-parse", []string{"pre-commit"}},
		{"git", "var", []string{"pre-commit"}},
		{"git", "checkout-index", []string{"pre-commit"}},
		{"gitleaks", "dir", []string{"pre-commit"}},
		{"id", "-un", message},
		{"git", "var", message},
		{"gitleaks", "stdin", message},
		{"id", "-un", []string{"history"}},
		{"git", "for-each-ref", []string{"history"}},
		{"git", "rev-list", []string{"history"}},
		{"git", "cat-file", []string{"history"}},
		{"gitleaks", "git", []string{"history"}},
	} {
		t.Run(c.args[0]+" without "+c.tool+" "+c.command, func(t *testing.T) {
			r := newRepo(t)
			r.write(".git/COMMIT_EDITMSG", "feat: add sums\n")
			r.git("commit", "-qm", "feat: add sums")
			r.replace(c.tool, "if [ \"$1\" = "+c.command+" ]; then echo broken >&2; exit 1; fi")
			r.expect("gate: "+c.tool+" "+c.command, c.args...)
		})
	}
}

func TestAnUnreadableScannerReportRefusesTheCommit(t *testing.T) {
	r := newRepo(t)
	r.replace("gitleaks", "echo nonsense; exit 0")
	r.expect("cannot read the gitleaks report", "pre-commit")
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

func TestNoRoomForTheStagedCopyRefusesTheCommit(t *testing.T) {
	r := newRepo(t)
	t.Setenv("TMPDIR", filepath.Join(r.dir, "missing"))
	r.expect("missing", "pre-commit")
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
