package gate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// checkCode checks that the code in tree is formatted, sound and tested. The
// tools that test the page are in the folder pageTools. app holds the names in
// the folder flipper-app as Git has them.
func checkCode(tree, coverage, pageTools string, app []string) error {
	problems := together(
		func() error { return checkProgram(tree, coverage) },
		func() error { return checkPage(filepath.Join(tree, "web"), pageTools) },
		func() error { return checkApp(filepath.Join(tree, "flipper-app"), app) },
	)
	if problems != nil {
		return fmt.Errorf("Refused: the code is not ready.\n\n%w", problems)
	}
	return nil
}

// together runs steps at the same time and returns all their problems.
func together(steps ...func() error) error {
	problems := make([]error, len(steps))
	var all sync.WaitGroup
	for i, step := range steps {
		all.Go(func() { problems[i] = step() })
	}
	all.Wait()
	return errors.Join(problems...)
}

func checkProgram(tree, coverage string) error {
	if _, err := os.Stat(filepath.Join(tree, "go.mod")); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	files, err := command(tree, nil, nil, "gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if files != "" {
		return errors.New(strings.ReplaceAll(files, "\n", " is not formatted\n"))
	}
	if err := goCommand(tree, "vet", "./..."); err != nil {
		return err
	}
	profile, err := testProgram(tree, coverage)
	if err != nil {
		return err
	}
	low, err := lowCoverage(profile)
	if err != nil {
		return err
	}
	if low != nil {
		return errors.New(strings.Join(low, "\n"))
	}
	return nil
}

// goCommand runs a Go command. An error holds all that it printed.
func goCommand(tree string, args ...string) error {
	// Hooks set variables that point Git at the user's repository. Tests that use
	// Git would change it.
	if out, err := command(tree, without("GIT_"), nil, "go", args...); err != nil {
		return fmt.Errorf("%w%s", err, out)
	}
	return nil
}

// The gate's own tests start many programs, which sometimes hang or crash under
// Go's race detector.
var gatePackage = regexp.MustCompile(`/(?:cmd|internal)/gate$`)

// testProgram runs all tests and returns a profile of the code that they ran.
func testProgram(tree, coverage string) (profile string, err error) {
	list, err := command(tree, nil, nil, "go", "list", "./...")
	if err != nil {
		return "", err
	}
	var own, others []string
	for name := range strings.FieldsSeq(list) {
		if gatePackage.MatchString(name) {
			own = append(own, name)
		} else {
			others = append(others, name)
		}
	}
	test := func(into *string, mode string, packages []string) func() error {
		return func() error {
			if packages == nil {
				return nil // an empty profile is refused later
			}
			// Go stops a test that hangs before the gate stops Go, and names it.
			// Without -trimpath, Go would run every test again in each new copy.
			timeout := limits["go"] - time.Minute
			err := goCommand(tree, append([]string{"test", mode, "-trimpath", "-timeout=" + timeout.String(),
				"-coverpkg=" + strings.Join(packages, ","), "-coverprofile=" + coverage + mode}, packages...)...)
			if err != nil {
				return err
			}
			content, err := os.ReadFile(coverage + mode)
			*into = string(content)
			return err
		}
	}
	var raced, plain string
	err = together(test(&raced, "-race", others), test(&plain, "-covermode=atomic", own))
	return raced + plain, err
}

// checkPage runs the page's own tests, which also measure their coverage.
func checkPage(page, tools string) error {
	if _, err := os.Stat(filepath.Join(page, "package.json")); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, err := os.Stat(tools); err != nil {
		return errors.New("gate: the page's tools are missing. Install them with: npm ci --prefix web --ignore-scripts")
	}
	tools, err := filepath.Abs(tools)
	if err == nil {
		err = os.Symlink(tools, filepath.Join(page, "node_modules"))
	}
	if err != nil {
		return err
	}
	// The same variables would point the page's tests at the user's repository.
	if out, err := command(page, without("GIT_"), nil, "node", "--run", "test"); err != nil {
		return fmt.Errorf("%w%s", err, out)
	}
	return nil
}

// checkApp runs the Flipper app's tests, which also measure their coverage.
// names are those in the folder app as Git has them.
func checkApp(app string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	// make reads a GNUmakefile or a makefile before the Makefile. A Mac's disk
	// keeps only one of two names that differ only in case, so the copy that the
	// checks run on can hold another file than Git does, whatever the case.
	for _, name := range names {
		if strings.EqualFold(name, "GNUmakefile") || (strings.EqualFold(name, "makefile") && name != "Makefile") {
			return fmt.Errorf("gate: flipper-app has a %s, which make may read instead of its Makefile", name)
		}
	}
	if !slices.Contains(names, "Makefile") {
		return errors.New("gate: flipper-app has no Makefile, so its tests can't run")
	}
	// make gets only what it needs: where programs and temporary files are, the
	// home folder that Homebrew needs, Xcode's folder and the language. The
	// developer's other settings would change what the checks do: MAKEFLAGS=n
	// runs nothing, LSAN_OPTIONS can let AddressSanitizer go on after a report,
	// and CCC_OVERRIDE_OPTIONS changes every call of clang.
	env := slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return !slices.Contains([]string{"PATH", "HOME", "TMPDIR", "DEVELOPER_DIR", "LANG"}, name) && !strings.HasPrefix(name, "LC_")
	})
	if out, err := command(app, env, nil, "make", "check"); err != nil {
		return fmt.Errorf("The Flipper app's tests or their coverage fail. Run them with: make -C flipper-app check\n%w%s", err, out)
	}
	return nil
}
