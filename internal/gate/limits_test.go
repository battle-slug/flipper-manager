package gate

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shorten makes the gate stop a program sooner.
func shorten(t *testing.T, program string, limit time.Duration) {
	before := limits[program]
	limits[program] = limit
	t.Cleanup(func() { limits[program] = before })
}

func TestEveryProgramHasATimeLimit(t *testing.T) {
	shorten(t, "others", 100*time.Millisecond)
	if _, err := command("", nil, nil, "sleep", "20"); err == nil || !strings.Contains(err.Error(), "gate: sleep 20: took longer than 100ms and was stopped") {
		t.Errorf("got error %v, want one that says what took too long", err)
	}
}

// What a program started itself can keep the output open after it is stopped.
func TestTheGateDoesNotWaitForOtherPrograms(t *testing.T) {
	t.Parallel()
	begin := time.Now()
	if _, err := command("", nil, nil, "sh", "-c", "sleep 20 & exit 1"); err == nil {
		t.Error("got no error")
	}
	if took := time.Since(begin); took > 15*time.Second {
		t.Errorf("the gate waited for %v", took)
	}
}

// Go knows which test hangs, the gate does not.
func TestAHangingTestIsNamed(t *testing.T) {
	shorten(t, "go", time.Minute+500*time.Millisecond)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":    "module example.com/m\n",
		"m_test.go": "package m\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestForever(t *testing.T) { time.Sleep(80 * time.Second) }\n",
	})
	if err := checkCode(dir, filepath.Join(t.TempDir(), "coverage"), "", nil); err == nil || !strings.Contains(err.Error(), "running tests:\n\t\tTestForever") {
		t.Errorf("got error %v, want one that names the test", err)
	}
}
