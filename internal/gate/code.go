package gate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// checkCode checks that the code in tree is formatted, sound and tested. The
// tools that test the page are in the folder pageTools. apps are the folders of
// the Flipper apps. How long each app's tests take goes to out.
func checkCode(ctx context.Context, tree, coverage, pageTools string, apps []string, out io.Writer) error {
	problems := together(
		func() error { return checkProgram(ctx, tree, coverage) },
		func() error { return checkPage(ctx, filepath.Join(tree, "web"), pageTools) },
		func() error { return checkApps(ctx, tree, apps, out) },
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

func checkProgram(ctx context.Context, tree, coverage string) error {
	if _, err := os.Stat(filepath.Join(tree, "go.mod")); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	files, err := command(ctx, tree, nil, nil, "gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if files != "" {
		return errors.New(strings.ReplaceAll(files, "\n", " is not formatted\n"))
	}
	if err := goCommand(ctx, tree, "vet", "./..."); err != nil {
		return err
	}
	profile, err := testProgram(ctx, tree, coverage)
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
func goCommand(ctx context.Context, tree string, args ...string) error {
	// Hooks set variables that point Git at the user's repository. Tests that use
	// Git would change it.
	if out, err := command(ctx, tree, without("GIT_"), nil, "go", args...); err != nil {
		return fmt.Errorf("%w%s", err, out)
	}
	return nil
}

// The gate's own tests start many programs, which sometimes hang or crash under
// Go's race detector.
var gatePackage = regexp.MustCompile(`/(?:cmd|internal)/gate$`)

// testProgram runs all tests and returns a profile of the code that they ran.
func testProgram(ctx context.Context, tree, coverage string) (profile string, err error) {
	list, err := command(ctx, tree, nil, nil, "go", "list", "./...")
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
			err := goCommand(ctx, tree, append([]string{"test", mode, "-trimpath", "-timeout=" + timeout.String(),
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
func checkPage(ctx context.Context, page, tools string) error {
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
	if out, err := command(ctx, page, without("GIT_"), nil, "node", "--run", "test"); err != nil {
		return fmt.Errorf("%w%s", err, out)
	}
	return nil
}
