package gate

import (
	"slices"
	"strings"
	"testing"
)

func TestLowCoverageNamesPackagesWithUntestedCode(t *testing.T) {
	const half = "m/a/a.go:1.1,2.2 49 1\nm/a/a.go:3.1,4.2 1 0\n" // 98%
	for _, c := range []struct {
		name, profile string
		want          []string
	}{
		{"exactly enough", half, nil},
		{"too little", "m/a/a.go:1.1,2.2 48 1\nm/a/b.go:3.1,4.2 2 0\n", []string{"m/a: tests run 96.0% of the code, and 98% is needed"}},
		{"none", "m/cmd/x/main.go:1.1,2.2 3 0\n", []string{"m/cmd/x: tests run 0.0% of the code, and 98% is needed"}},
		{"every package on its own", half + "m/b/b.go:1.1,2.2 1 0\n", []string{"m/b: tests run 0.0% of the code, and 98% is needed"}},
		{"the same code seen by two test programs", "m/a/a.go:1.1,2.2 5 0\nm/a/a.go:1.1,2.2 5 2\nm/a/a.go:1.1,2.2 5 0\n", nil},
		{"generated code", half + "m/pb/x.pb.go:1.1,2.2 900 0\n", nil},
		{"code written by hand in a folder for generated code", half + "m/pb/hand.go:1.1,2.2 5 0\n", []string{"m/pb: tests run 0.0% of the code, and 98% is needed"}},
		{"two packages with too little", "m/a/a.go:1.1,2.2 1 0\nm/b/b.go:1.1,2.2 1 0\n", []string{"m/a: tests run 0.0% of the code, and 98% is needed", "m/b: tests run 0.0% of the code, and 98% is needed"}},
		{"rounding never helps", "m/a/a.go:1.1,2.2 9799 1\nm/a/a.go:3.1,4.2 201 0\n", []string{"m/a: tests run 97.9% of the code, and 98% is needed"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := lowCoverage("mode: atomic\n" + c.profile)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestLowCoverageRefusesAProfileItCannotRead(t *testing.T) {
	for _, profile := range []string{"", "mode: atomic\n", "mode: atomic\nnonsense\n", "mode: atomic\nm/a/a.go:1.1,2.2 many 1\n", "mode: atomic\nm/a/a.go:1.1,2.2 1 often\n", "mode: atomic\nnocolon 1 1\n"} {
		if _, err := lowCoverage(profile); err == nil {
			t.Errorf("%q: got no error", strings.TrimSpace(profile))
		}
	}
}
