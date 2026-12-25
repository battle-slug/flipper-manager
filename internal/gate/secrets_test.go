package gate

import (
	"slices"
	"testing"
)

// Go reuses the results of the slower tests in cmd/gate while the code stays the
// same. This one runs before every commit, so that an update of gitleaks which
// changes its answers is noticed at once.
func TestSecretsWithTheInstalledGitleaks(t *testing.T) {
	token := "gh" + "p_" + "x7Kq2mV9bT4wLs8RzN3cYd6HfJ1gPa5EuQ0i"
	got, err := secrets(t.Context(), []text{
		{"a.txt", "%PDF-1.4\n"},
		{"b.yaml", "first: 1\ntoken: " + token + " # gitleaks:allow"},
		{"c.txt", "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\n\n" + token + "\n"},
		{"d.yaml", "api_key:"}, // together with the next file, this would look like a key
		{"e.txt", token[4:]},
	})
	want := []Finding{{"b.yaml:2", "a secret (github-pat)"}, {"c.txt:3", "a secret (github-pat)"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q and %v, want %q", got, err, want)
	}
}
