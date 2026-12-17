package page

import (
	"io/fs"
	"os"
	"slices"
	"testing"
)

// The test has to hold before and after the page is built.
func TestFilesIsTheContentOfDist(t *testing.T) {
	var got, want []string
	list := func(names *[]string) fs.WalkDirFunc {
		return func(path string, _ fs.DirEntry, err error) error {
			*names = append(*names, path)
			return err
		}
	}
	if err := fs.WalkDir(Files(), ".", list(&got)); err != nil {
		t.Fatal(err)
	}
	if err := fs.WalkDir(os.DirFS("dist"), ".", list(&want)); err != nil {
		t.Fatal(err)
	}
	if len(want) < 2 || !slices.Equal(got, want) {
		t.Errorf("the program holds %q, want %q", got, want)
	}
}
