package gate

import (
	"strings"
	"testing"
)

func TestObjectsRefusesDamagedInput(t *testing.T) {
	const id = "1234567890123456789012345678901234567890"
	for _, c := range []struct{ name, batch string }{
		{"no header", "nonsense"},
		{"a missing object", id + " missing\n"},
		{"a size that is not a number", "blob " + id + " many x\nabc\n"},
		{"a negative size", "blob " + id + " -1 x\nabc\n"},
		{"content that is cut short", "blob " + id + " 4 x\nabc"},
		{"a folder entry without an end", "tree " + id + " 7 \n100644 \n"},
		{"a folder entry without a name", "tree " + id + " 27 \n100644\x00" + strings.Repeat("i", 20) + "\n"},
		{"a folder entry that is cut short", "tree " + id + " 28 \n100644 a\x00" + strings.Repeat("i", 19) + "\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := NewScanner(nil).objects(c.batch); err == nil {
				t.Error("got no error")
			}
		})
	}
}

// Files can hold anything. Checking them must never fail or show what is private.
func FuzzFile(f *testing.F) {
	f.Add("docs/plan.md", []byte("by Jane Q. Doe\n"))
	f.Add("a\x00/..//b", []byte("\xff\xfe\x00jane.q.doe@"))
	f.Add("", []byte("h1:/sha512-"))
	s := NewScanner([]Term{{What: "a", Text: "Jane Q. Doe"}, {What: "b", Text: "jd"}})
	f.Fuzz(func(t *testing.T, path string, content []byte) {
		for _, finding := range s.File(path, content) {
			if strings.Contains(strings.ToLower(finding.String()), "jane q. doe") {
				t.Errorf("shows private text: %q", finding)
			}
		}
	})
}
