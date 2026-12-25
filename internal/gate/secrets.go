package gate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// text is a file or message in which to look for keys.
type text struct {
	where   string
	content string
}

// between comes before each text, so that gitleaks never takes the end of one
// and the beginning of the next for a key. It also skips all of its input if
// that begins like a PDF or an archive.
const between = "\n\n-\n\n"

// settings are the default rules of gitleaks with one exception, the sample key
// of the WebSocket standard.
const settings = `GITLEAKS_CONFIG_TOML=
[extend]
useDefault = true
[[allowlists]]
regexes = ['^dGhlIHNhbXBsZSBub25jZQ==$']
`

// secrets asks gitleaks for keys, passwords and tokens. It sees all texts as
// one, because it skips some files by their names. It gets no other settings,
// because one that allows a single false alarm can switch off every rule.
func secrets(ctx context.Context, texts []text) ([]Finding, error) {
	empty, err := os.MkdirTemp("", "flipper-gate-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(empty)
	var all strings.Builder
	var starts []int // the line on which each text begins
	line := 1
	for _, t := range texts {
		all.WriteString(between + t.content)
		line += strings.Count(between, "\n")
		starts = append(starts, line)
		line += strings.Count(t.content, "\n")
	}
	out, err := command(ctx, empty, append(without("GITLEAKS_"), settings), strings.NewReader(all.String()), "gitleaks", "stdin", "--no-banner", "--redact",
		"--ignore-gitleaks-allow", "--log-level=error", "--exit-code=0", "--report-format=json", "--report-path=-")
	if err != nil {
		return nil, err
	}
	var leaks []struct {
		RuleID    string
		StartLine int
	}
	if err := json.Unmarshal([]byte(out), &leaks); err != nil {
		return nil, fmt.Errorf("gate: cannot read the gitleaks report: %w", err)
	}
	var findings []Finding
	for _, l := range leaks {
		after, _ := slices.BinarySearch(starts, l.StartLine+1)
		i := after - 1
		findings = append(findings, Finding{texts[i].where + ":" + strconv.Itoa(l.StartLine-starts[i]+1), "a secret (" + l.RuleID + ")"})
	}
	return findings, nil
}
