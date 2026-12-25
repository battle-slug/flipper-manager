package signals_test

import (
	"slices"
	"testing"

	"flippermanager/internal/signals"
)

// A splinter becomes part of what is around it.
func TestWithoutSplinters(t *testing.T) {
	for name, test := range map[string]struct{ lengths, want []int }{
		"a clean signal":                 {[]int{500, -1000, 500, -2000}, []int{500, -1000, 500, -2000}},
		"a splinter in a pause":          {[]int{500, -300, 40, -660, 500, -1000}, []int{500, -1000, 500, -1000}},
		"two of them":                    {[]int{555, -290, 31, -292, 65, -1248, 629}, []int{555, -1926, 629}},
		"a gap in a pulse":               {[]int{230, -40, 230, -1000}, []int{500, -1000}},
		"both, one after the other":      {[]int{500, -900, 60, -60, 400, -1000}, []int{500, -1020, 400, -1000}},
		"noise before and after it":      {[]int{40, -700, 60, -900, 500, -1000, 500, -900, 30}, []int{500, -1000, 500, -930}},
		"what is just long enough stays": {[]int{150, -150, 150, -150}, []int{150, -150, 150, -150}},
		"nothing but splinters":          {[]int{40, -700, 60, -900}, nil},
		"nothing":                        {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := signals.Recording{Frequency: 433920000, Lengths: test.lengths}
			if got := r.WithoutSplinters(); !slices.Equal(got.Lengths, test.want) || got.Frequency != r.Frequency || got.FM {
				t.Errorf("%v became %+v, want %v", test.lengths, got, test.want)
			}
		})
	}
}
