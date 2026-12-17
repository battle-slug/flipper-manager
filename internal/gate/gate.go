package gate

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const usage = `Checks that keep private data, keys and untested code out of this repository.

  go run ./cmd/gate install           switch the checks on in this copy of the repository
  go run ./cmd/gate pre-commit        check what is staged
  go run ./cmd/gate commit-msg FILE   check a commit message
  go run ./cmd/gate history           check everything the repository has ever held`

// Main runs one check in the repository at dir and returns an exit code.
func Main(dir string, args []string, out io.Writer) int {
	g := gate{dir}
	var err error
	switch {
	case slices.Equal(args, []string{"install"}):
		if err = g.install(); err == nil {
			fmt.Fprintln(out, "Git now checks every commit in this folder. Commit with: TZ=UTC git commit")
		}
	case slices.Equal(args, []string{"pre-commit"}):
		err = g.preCommit()
	case len(args) == 2 && args[0] == "commit-msg":
		err = g.commitMessage(args[1])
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
	dir string
}

// install makes Git run the checks in this copy of the repository.
func (g gate) install() error {
	if _, err := command(g.dir, nil, "gitleaks", "version"); err != nil {
		return err
	}
	_, err := g.git(nil, "config", "core.hooksPath", ".githooks")
	return err
}

// preCommit checks the next commit: who makes it, and an exact copy of what is
// staged, which can differ from what is on disk.
func (g gate) preCommit() error {
	temp, err := os.MkdirTemp("", "flipper-gate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	tree := filepath.Join(temp, "staged")
	err = g.refuse(g.identities, func(s *Scanner) ([]Finding, error) {
		if _, err := g.git(nil, "checkout-index", "--all", "--prefix="+tree+"/"); err != nil {
			return nil, err
		}
		return s.files(os.DirFS(tree))
	}, func(s *Scanner) ([]Finding, error) {
		return s.secrets(tree, nil, "dir", ".")
	})
	if err != nil {
		return err
	}
	return checkCode(tree, filepath.Join(temp, "coverage"), filepath.Join(g.dir, "web/node_modules"))
}

// Git shows these notes in the editor and removes them afterwards. Without an
// editor, lines that start with # stay in the message.
var (
	editorNotes = regexp.MustCompile(`(?m)^# Please enter `)
	note        = regexp.MustCompile(`(?m)^#.*$`)
)

const scissors = "# ------------------------ >8 ------------------------"

// commitMessage checks a message, and who makes the commit, because merges do
// not run the pre-commit hook.
func (g gate) commitMessage(file string) error {
	raw, err := os.ReadFile(filepath.Join(g.dir, file))
	if err != nil {
		return err
	}
	message := string(raw)
	if editorNotes.MatchString(message) {
		message, _, _ = strings.Cut(message, scissors)
		message = note.ReplaceAllString(message, "")
	}
	return g.refuse(g.identities, func(s *Scanner) ([]Finding, error) {
		leaks, err := s.secrets(g.dir, strings.NewReader(message), "stdin")
		return append(s.Text("message", []byte(message)), leaks...), err
	})
}

// history checks everything that any branch or tag still holds, including what
// later commits removed.
func (g gate) history() error {
	return g.refuse(g.names, g.objects, func(s *Scanner) ([]Finding, error) {
		return s.secrets(g.dir, nil, "git", ".")
	})
}

// identities checks the names, addresses and time zones of the next commit.
func (g gate) identities(*Scanner) ([]Finding, error) {
	author, err := g.git(nil, "var", "GIT_AUTHOR_IDENT")
	committer, err2 := g.git(nil, "var", "GIT_COMMITTER_IDENT")
	return append(Identity("author", strings.TrimSpace(author)), Identity("committer", strings.TrimSpace(committer))...), errors.Join(err, err2)
}

// names checks the names of branches and tags.
func (g gate) names(s *Scanner) ([]Finding, error) {
	names, err := g.git(nil, "for-each-ref", "--format=%(refname:short)")
	var findings []Finding
	for _, f := range s.Text("", []byte(names)) {
		findings = append(findings, Finding{"a branch or tag name", f.What})
	}
	return findings, err
}

// objects checks every commit, tag, folder and file.
func (g gate) objects(s *Scanner) ([]Finding, error) {
	list, err := g.git(nil, "rev-list", "--objects", "--all")
	if err != nil {
		return nil, err
	}
	batch, err := g.git(strings.NewReader(list), "cat-file", "--batch="+objectFormat)
	if err != nil {
		return nil, err
	}
	return s.objects(batch)
}

// check looks for private data in one place. If it cannot look, the commit is
// refused as well.
type check func(*Scanner) ([]Finding, error)

// refuse runs the checks and returns an error that says what they found and
// what to do about it.
func (g gate) refuse(checks ...check) error {
	scanner, err := g.scanner()
	if err != nil {
		return err
	}
	var private strings.Builder
	var zone bool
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
			zone = zone || f.What == timeZone
		}
	}
	if len(seen) == 0 {
		return nil
	}
	advice := "Take it out, stage the change and commit again."
	if zone {
		advice += " To leave out your time zone, commit with: TZ=UTC git commit"
	}
	return errors.New("Refused: private data must stay out of this repository.\n\n" + private.String() + "\n" + advice)
}

// scanner knows the words that are private on this Mac, and those on the
// user's own list, which Git never commits.
func (g gate) scanner() (*Scanner, error) {
	terms, err := LocalTerms(RunCommand)
	if err != nil {
		return nil, err
	}
	path, err := g.git(nil, "rev-parse", "--path-format=absolute", "--git-path", "info/private-terms")
	if err != nil {
		return nil, err
	}
	list, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return NewScanner(append(terms, OwnTerms(string(list))...)), nil
}

func (g gate) git(input io.Reader, args ...string) (string, error) {
	return command(g.dir, input, "git", args...)
}

// command runs a program in dir and returns what it printed. An error holds
// only what the program said about the problem.
func command(dir string, input io.Reader, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var problem bytes.Buffer
	cmd.Dir, cmd.Stdin, cmd.Stderr = dir, input, &problem
	if name == "go" {
		// Hooks set variables that point Git at the user's repository. Tests
		// that use Git would change it.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "GIT_") })
	}
	out, err := cmd.Output()
	if name == "gitleaks" && errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("gate: gitleaks is missing. Install it with: brew install gitleaks")
	}
	if err != nil {
		return string(out), fmt.Errorf("gate: %s: %w\n%s", strings.Join(append([]string{name}, args...), " "), err, problem.String())
	}
	return string(out), nil
}

// files checks every file, and for a link the path that it points to.
func (s *Scanner) files(tree fs.FS) ([]Finding, error) {
	var findings []Finding
	err := fs.WalkDir(tree, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			target, err := fs.ReadLink(tree, name)
			findings = append(findings, s.File(name, []byte(target))...)
			return err
		}
		content, err := fs.ReadFile(tree, name)
		findings = append(findings, s.File(name, content)...)
		return err
	})
	return findings, err
}

// secrets asks gitleaks for keys, passwords and tokens.
func (s *Scanner) secrets(dir string, input io.Reader, args ...string) ([]Finding, error) {
	args = append(args, "--no-banner", "--redact", "--ignore-gitleaks-allow", "--log-level=error",
		"--exit-code=0", "--report-format=json", "--report-path=-")
	out, err := command(dir, input, "gitleaks", args...)
	if err != nil {
		return nil, err
	}
	var leaks []struct {
		RuleID, File string
		StartLine    int
	}
	if err := json.Unmarshal([]byte(out), &leaks); err != nil {
		return nil, fmt.Errorf("gate: cannot read the gitleaks report: %w", err)
	}
	var findings []Finding
	for _, l := range leaks {
		where := cmp.Or(s.mask(l.File), "message")
		findings = append(findings, Finding{where + ":" + strconv.Itoa(l.StartLine), "a secret (" + l.RuleID + ")"})
	}
	return findings, nil
}
