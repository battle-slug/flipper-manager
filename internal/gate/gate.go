package gate

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

const usage = `Checks that keep private data, keys and untested code out of this repository.

  go run ./cmd/gate install             switch the checks on in this copy of the repository
  go run ./cmd/gate pre-commit          check what is staged
  go run ./cmd/gate commit-msg FILE     check a commit message
  go run ./cmd/gate pre-push NAME URL   check what a push sends, which Git lists for the hook
  go run ./cmd/gate history             check everything the repository has ever held`

// Main runs one check in the repository at dir and returns an exit code.
func Main(ctx context.Context, dir string, args []string, in io.Reader, out io.Writer) int {
	g := gate{ctx: ctx, dir: dir}
	var err error
	switch {
	case slices.Equal(args, []string{"install"}):
		var list string
		if list, err = g.install(); err == nil {
			fmt.Fprintf(out, "Git now checks every commit and push in this repository. Commit with: TZ=UTC git commit\nAdd your own private words to: %s\n", list)
		}
	case slices.Equal(args, []string{"pre-commit"}):
		err = g.preCommit(out)
	case len(args) == 2 && args[0] == "commit-msg":
		err = g.commitMessage(args[1])
	case len(args) == 3 && args[0] == "pre-push":
		err = g.prePush(args[2], in)
	case slices.Equal(args, []string{"history"}):
		err = g.history()
	default:
		fmt.Fprintln(out, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	return 0
}

type gate struct {
	ctx   context.Context // ends when the gate is told to stop
	dir   string
	index string // a staging area other than the repository's own
}

// firstList explains a new private word list.
const firstList = `# Words that are private to you, one per line: names, places, phone numbers.
# The checks refuse them everywhere. Git never commits this list.
# docs/development.md says what belongs here.
`

//go:embed hook.sh
var hook []byte

// install makes Git run the checks in every work folder of this repository. The
// hooks and the program go to Git's own folder for hooks, because a branch may
// not have them. All work folders share it, and it moves with the repository.
// It returns where the private word list is.
func (g gate) install() (list string, err error) {
	shared, err := g.shared()
	if err != nil {
		return "", err
	}
	hooks, list := filepath.Join(shared, "hooks"), filepath.Join(shared, wordList)
	err = errors.Join(os.MkdirAll(hooks, 0o755), os.MkdirAll(filepath.Dir(list), 0o755))
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push"} {
		file := filepath.Join(hooks, name)
		// Git skips a hook that it may not run.
		err = errors.Join(err, os.WriteFile(file, hook, 0o755), os.Chmod(file, 0o755))
	}
	if _, missing := os.Stat(list); errors.Is(missing, fs.ErrNotExist) {
		err = errors.Join(err, os.WriteFile(list, []byte(firstList), 0o600))
	}
	// Older checks set this. Git fails if it is not set.
	g.git(nil, "config", "--unset-all", "core.hooksPath")
	for _, step := range [][]string{
		{"gitleaks", "version"},
		{"go", "build", "-o", filepath.Join(hooks, "gate"), "./cmd/gate"},
		// A signature shows whose key made it.
		{"git", "config", "commit.gpgsign", "false"},
		{"git", "config", "tag.gpgsign", "false"},
	} {
		if err == nil {
			_, err = command(g.ctx, g.dir, nil, nil, step[0], step[1:]...)
		}
	}
	if err != nil {
		return list, err
	}
	// The user's own Git settings can send Git to another folder.
	used, err := g.git(nil, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
	if err == nil && strings.TrimSpace(used) != hooks {
		err = errors.New("gate: Git looks for hooks in another folder. Remove that setting with: git config --global --unset core.hooksPath")
	}
	return list, err
}

// shared returns the Git folder that all work folders of the repository share.
func (g gate) shared() (string, error) {
	folder, err := g.git(nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return strings.TrimSpace(folder), err
}

// wordList is the user's own list, in the shared Git folder.
const wordList = "info/private-terms"

// preCommit checks the next commit: who makes it, and an exact copy of what is
// staged, which can differ from what is on disk. How long the tests of each
// Flipper app take goes to out.
func (g gate) preCommit(out io.Writer) error {
	if err := g.ownCode(); err != nil {
		return err
	}
	temp, err := os.MkdirTemp("", "flipper-gate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	tree, err := g.staged()
	if err != nil {
		return err
	}
	files := filepath.Join(temp, "staged")
	if err := g.refuse(adviceForCommit, g.identities, g.objects(tree)); err != nil {
		return err
	}
	apps, err := g.apps(tree)
	if err != nil {
		return err
	}
	if err := g.export(tree, files, filepath.Join(temp, "index")); err != nil {
		return err
	}
	if err := checkCode(g.ctx, files, filepath.Join(temp, "coverage"), filepath.Join(g.dir, "web/node_modules"), apps, out); err != nil {
		return err
	}
	after, err := g.staged()
	if err == nil && after != tree {
		err = errors.New("What is staged changed during the check. Commit again.")
	}
	return err
}

// ownCode refuses a commit while the gate's own code has changes that are not
// staged. The hook runs that code from the work folder, so the commit would be
// checked with code that it does not hold.
func (g gate) ownCode() error {
	// On a branch without that code, the hook runs the installed program.
	if _, err := os.Stat(filepath.Join(g.dir, "cmd/gate/main.go")); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	// go run also compiles files that Git does not know.
	list, err := g.git(nil, "status", "--porcelain", "--untracked-files=all", "--", "cmd/gate", "internal/gate", "go.mod", "go.sum")
	if err != nil {
		return err
	}
	var files string
	for line := range strings.Lines(list) {
		// Two letters come before each file. The second says what is not staged.
		if line[1] != ' ' {
			files += "\n  " + strings.TrimSpace(line[3:])
		}
	}
	if files != "" {
		return errors.New("gate: the checks' own code has changes that are not staged, and they would check this commit. Stage them or undo them:" + files)
	}
	return nil
}

// staged returns the Git tree that the next commit will hold.
func (g gate) staged() (string, error) {
	tree, err := g.git(nil, "write-tree")
	return strings.TrimSpace(tree), err
}

// export writes the files of a Git tree to a folder. It uses a staging area of
// its own, so that marks on the user's files play no part.
func (g gate) export(tree, folder, index string) error {
	g.index = index
	_, err := g.git(nil, "read-tree", tree)
	if err != nil {
		return err
	}
	// Of two names that differ only in case, a Mac's disk keeps the last one.
	_, err = g.git(nil, "checkout-index", "--all", "--force", "--prefix="+folder+"/")
	return err
}

// Git shows notes in the editor. The last of them says if it will remove them
// afterwards, and a cut line after it ends what Git keeps. An old message that is
// used again can hold such text further up. So can a message that nobody edited:
// Git sets GIT_EDITOR to a colon then, and keeps everything.
var (
	notesGo = regexp.MustCompile(`(?s)^(?:.*\n)?# [^\n]*with '#' will be ignored`)
	note    = regexp.MustCompile(`(?m)^#.*$`)
)

const scissors = "# ------------------------ >8 ------------------------"

// commitMessage checks a message, and who makes the commit, because merges do
// not run the pre-commit hook.
func (g gate) commitMessage(file string) error {
	if !filepath.IsAbs(file) {
		file = filepath.Join(g.dir, file)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	message := string(raw)
	if notes := notesGo.FindString(message); notes != "" && os.Getenv("GIT_EDITOR") != ":" {
		kept, _, _ := strings.Cut(message[len(notes):], scissors)
		message = note.ReplaceAllString(notes+kept, "")
	}
	return g.refuse(adviceForCommit, g.identities, func(s *Scanner) ([]Finding, error) {
		leaks, err := secrets(g.ctx, []text{{"message", message}})
		return append(s.Text("message", []byte(message)), leaks...), err
	})
}

// prePush checks what a push to an address sends. Git describes each branch or
// tag on a line: its name and commit here, then its name and commit on the server.
func (g gate) prePush(address string, lines io.Reader) error {
	list, err := io.ReadAll(lines)
	if err != nil {
		return err
	}
	var commits []string
	var names strings.Builder
	for line := range strings.Lines(string(list)) {
		// The name here can contain spaces, such as HEAD@{1 day ago}.
		fields := strings.Fields(line)
		if len(fields) < 4 {
			return fmt.Errorf("gate: cannot read %q, which Git should have written", line)
		}
		last := fields[len(fields)-3:]
		if strings.Trim(last[0], "0") == "" {
			continue // it is taken off the server
		}
		commits = append(commits, last[0])
		names.WriteString(last[1] + "\n")
	}
	// What the server has cannot be changed here. Only the server itself knows
	// what that is: a remote can have a new address. Its commits can be missing
	// in this copy, so from there on Git ignores those it does not know.
	has, err := g.git(nil, "ls-remote", address)
	if err != nil {
		return err
	}
	from := append(commits, "--ignore-missing", "--not")
	for line := range strings.Lines(has) {
		commit, _, _ := strings.Cut(line, "\t")
		from = append(from, commit)
	}
	return g.refuse(adviceForPush, branchNames(names.String()), g.objects(from...))
}

// history checks everything that any branch or tag still holds, including what
// later commits removed. A stash is never pushed.
func (g gate) history() error {
	names, err := g.git(nil, "for-each-ref", "--format=%(refname:short)")
	if err != nil {
		return err
	}
	return g.refuse(adviceForPush, branchNames(names), g.objects("--exclude=refs/stash", "--all"))
}

// identities checks the names, addresses and time zones of the next commit.
func (g gate) identities(s *Scanner) ([]Finding, error) {
	author, err := g.git(nil, "var", "GIT_AUTHOR_IDENT")
	committer, err2 := g.git(nil, "var", "GIT_COMMITTER_IDENT")
	return append(s.Identity("author", strings.TrimSpace(author)), s.Identity("committer", strings.TrimSpace(committer))...), errors.Join(err, err2)
}

// branchNames checks the names of branches and tags, one per line.
func branchNames(names string) check {
	return func(s *Scanner) ([]Finding, error) {
		var findings []Finding
		for _, f := range s.Text("", []byte(names)) {
			findings = append(findings, Finding{"a branch or tag name", f.What})
		}
		return findings, nil
	}
}

// objects checks every commit, tag, folder and file that can be reached from
// what git rev-list is asked for.
func (g gate) objects(from ...string) check {
	return func(s *Scanner) ([]Finding, error) {
		// Each commit comes before the files and folders that it brought in.
		list, err := g.git(nil, append([]string{"rev-list", "--objects", "--in-commit-order", "--topo-order", "--reverse"}, from...)...)
		if err != nil {
			return nil, err
		}
		batch, err := g.git(strings.NewReader(list), "cat-file", "--batch="+objectFormat)
		if err != nil {
			return nil, err
		}
		findings, texts, err := s.objects(batch)
		if err != nil {
			return nil, err
		}
		leaks, err := secrets(g.ctx, texts)
		return append(findings, leaks...), err
	}
}

// check looks for private data in one place. If it cannot look, the commit is
// refused as well.
type check func(*Scanner) ([]Finding, error)

const (
	adviceForCommit = `Take it out, stage the change and commit again. If it is your time zone, commit with: TZ=UTC git commit
docs/development.md lists made-up examples that are accepted.`

	adviceForPush = `Repair what is named above, then push again. <commit> is the last one that the server has, such as origin/main, or --root if it has none.
  Time zones: TZ=UTC git rebase --force-rebase --reset-author-date <commit>
  Names and addresses: TZ=UTC git rebase --exec 'git commit --amend --no-edit --no-verify --reset-author' <commit>
  Branches and tags: rename the branch, or delete the tag and make it again
  Everything else: git rebase --interactive <commit>, and take it out of the first commit that has it`
)

// refuse runs the checks and returns an error that says what they found and
// what to do about it.
func (g gate) refuse(advice string, checks ...check) error {
	scanner, err := g.scanner()
	if err != nil {
		return err
	}
	var private strings.Builder
	seen := map[Finding]bool{}
	for _, look := range checks {
		findings, err := look(scanner)
		if err != nil {
			return err
		}
		for _, f := range findings {
			if !seen[f] {
				seen[f] = true
				private.WriteString("  " + f.String() + "\n")
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	return errors.New("Refused: private data must stay out of this repository.\n\n" + private.String() + "\n" + advice)
}

// scanner knows the words that are private on this Mac, and those on the
// user's own list, which Git never commits.
func (g gate) scanner() (*Scanner, error) {
	terms, err := LocalTerms(RunCommand(g.ctx))
	if err != nil {
		return nil, err
	}
	shared, err := g.shared()
	if err != nil {
		return nil, err
	}
	list, err := os.ReadFile(filepath.Join(shared, wordList))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("gate: Your private word list is missing. Create it with: go run ./cmd/gate install")
	}
	if err != nil {
		return nil, err
	}
	first, err := g.git(nil, "rev-list", "--no-commit-header", "--format=%ae", "--max-parents=0", "--branches")
	if err != nil {
		return nil, err
	}
	own, err := OwnTerms(string(list))
	if err != nil {
		return nil, err
	}
	s := NewScanner(append(terms, own...))
	s.owners = strings.Fields(first)
	return s, nil
}

func (g gate) git(input io.Reader, args ...string) (string, error) {
	// A replaced object hides the original, which git push sends all the same.
	env := append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1")
	if g.index != "" {
		env = append(env, "GIT_INDEX_FILE="+g.index)
	}
	return command(g.ctx, g.dir, env, input, "git", args...)
}

// without returns the environment without the variables that start with prefix.
func without(prefix string) []string {
	return slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, prefix) })
}

// limits says how long a program may take, so that one that hangs does not block
// a commit for ever.
var limits = map[string]time.Duration{"go": 5 * time.Minute, "node": 5 * time.Minute, "make": 5 * time.Minute, "others": time.Minute}

// command runs a program in dir and returns what it printed. An error holds
// only what the program said about the problem.
func command(ctx context.Context, dir string, env []string, input io.Reader, name string, args ...string) (string, error) {
	limit := cmp.Or(limits[name], limits["others"])
	ctx, cancel := context.WithTimeoutCause(ctx, limit, fmt.Errorf("took longer than %v and was stopped", limit))
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// A program gets a group of its own, which is stopped as a whole. Otherwise
	// the tests that make started would run on. git stays in the gate's group,
	// because the terminal lets no other one ask for a password before a push.
	if name != "git" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	}
	cmd.WaitDelay = 2 * time.Second // what it started itself can still run after it has ended
	var problem bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stderr = dir, env, input, &problem
	out, err := cmd.Output()
	if name == "gitleaks" && errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("gate: gitleaks is missing. Install it with: brew install gitleaks")
	}
	if ctx.Err() != nil {
		err = context.Cause(ctx) // its limit, or a signal to the gate
	}
	if err != nil {
		return string(out), fmt.Errorf("gate: %s %s: %w\n%s", name, args[0], err, problem.String())
	}
	return string(out), nil
}
