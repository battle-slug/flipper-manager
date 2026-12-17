package gate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// checkCode checks that the code in tree is formatted, sound and tested. The
// tools that test the page are in the folder pageTools.
func checkCode(tree, coverage, pageTools string) error {
	var program, page error
	var both sync.WaitGroup
	both.Go(func() { program = checkProgram(tree, coverage) })
	both.Go(func() { page = checkPage(filepath.Join(tree, "web"), pageTools) })
	both.Wait()
	if problems := errors.Join(program, page); problems != nil {
		return fmt.Errorf("Refused: the code is not ready.\n\n%w", problems)
	}
	return nil
}

func checkProgram(tree, coverage string) error {
	files, err := command(tree, nil, "gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if files != "" {
		return errors.New(strings.ReplaceAll(files, "\n", " is not formatted\n"))
	}
	if out, err := command(tree, nil, "go", "vet", "./..."); err != nil {
		return fmt.Errorf("%w%s", err, out)
	}
	if out, err := command(tree, nil, "go", "test", "-race", "-trimpath", "-coverpkg=./...", "-coverprofile="+coverage, "./..."); err != nil {
		return fmt.Errorf("%w%s", err, out)
	}
	profile, _ := os.ReadFile(coverage) // an empty profile is refused below
	low, err := lowCoverage(string(profile))
	if err != nil {
		return err
	}
	if low != nil {
		return errors.New(strings.Join(low, "\n"))
	}
	return nil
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
	if out, err := command(page, nil, "node", "--run", "test"); err != nil {
		return fmt.Errorf("%w%s", err, out)
	}
	return nil
}
