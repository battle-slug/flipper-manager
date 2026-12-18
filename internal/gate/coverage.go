package gate

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// minCoverage is how much of every package tests must run, in percent.
const minCoverage = 98

// lowCoverage reads a Go coverage profile and describes the packages whose
// code is not tested enough. Generated code does not count.
func lowCoverage(profile string) ([]string, error) {
	// The same block appears once for every test program that contains it.
	statements, ran := map[string]int{}, map[string]bool{}
	for line := range strings.Lines(strings.ReplaceAll(profile, "mode: atomic\n", "")) {
		fields := strings.Fields(line)
		if len(fields) != 3 || !strings.Contains(fields[0], ":") {
			return nil, fmt.Errorf("gate: cannot read coverage line %q", line)
		}
		n, err := strconv.Atoi(fields[1])
		times, err2 := strconv.Atoi(fields[2])
		if err := errors.Join(err, err2); err != nil {
			return nil, fmt.Errorf("gate: cannot read coverage line %q: %w", line, err)
		}
		statements[fields[0]] = n
		ran[fields[0]] = ran[fields[0]] || times > 0
	}
	if len(statements) == 0 {
		return nil, errors.New("gate: the coverage profile is empty")
	}
	all, tested := map[string]int{}, map[string]int{}
	for block, n := range statements {
		file, _, _ := strings.Cut(block, ":")
		if strings.HasSuffix(file, ".pb.go") {
			continue
		}
		all[path.Dir(file)] += n
		if ran[block] {
			tested[path.Dir(file)] += n
		}
	}
	var low []string
	for _, pkg := range slices.Sorted(maps.Keys(all)) {
		if tested[pkg]*100 < all[pkg]*minCoverage {
			tenths := tested[pkg] * 1000 / all[pkg]
			low = append(low, fmt.Sprintf("%s: tests run %d.%d%% of the code, and %d%% is needed", pkg, tenths/10, tenths%10, minCoverage))
		}
	}
	return low, nil
}
