package gate

import (
	"os"
	"strings"
	"testing"
)

// TestMain keeps the tests away from the user's repository. Git sets variables
// that point at it for a hook, for rebase --exec and for its aliases.
func TestMain(m *testing.M) {
	for _, setting := range os.Environ() {
		if name, _, _ := strings.Cut(setting, "="); strings.HasPrefix(name, "GIT_") {
			os.Unsetenv(name)
		}
	}
	os.Exit(m.Run())
}
