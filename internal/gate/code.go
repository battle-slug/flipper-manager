package gate

import (
	"errors"
	"os"
	"strings"
)

// checkCode checks that the Go code in tree is formatted, sound and tested.
func checkCode(tree, coverage string) error {
	files, err := command(tree, nil, "gofmt", "-l", ".")
	if err != nil {
		return notReady(err.Error())
	}
	if files != "" {
		return notReady(strings.ReplaceAll(files, "\n", " is not formatted\n"))
	}
	if out, err := command(tree, nil, "go", "vet", "./..."); err != nil {
		return notReady(err.Error() + out)
	}
	if out, err := command(tree, nil, "go", "test", "-race", "-trimpath", "-coverpkg=./...", "-coverprofile="+coverage, "./..."); err != nil {
		return notReady(err.Error() + out)
	}
	profile, _ := os.ReadFile(coverage) // an empty profile is refused below
	low, err := lowCoverage(string(profile))
	if err != nil {
		return notReady(err.Error())
	}
	if low != nil {
		return notReady(strings.Join(low, "\n"))
	}
	return nil
}

func notReady(problem string) error {
	return errors.New("Refused: the code is not ready.\n\n" + strings.TrimSpace(problem))
}
