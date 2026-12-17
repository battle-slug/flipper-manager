package gate

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// objectFormat makes git cat-file print: type, name, size and, for files and
// folders, the path.
const objectFormat = "%(objecttype) %(objectname) %(objectsize) %(rest)"

// objects looks for private data in the output of git cat-file --batch.
func (s *Scanner) objects(batch string) ([]Finding, error) {
	var findings []Finding
	for batch != "" {
		header, rest, _ := strings.Cut(batch, "\n")
		fields := strings.SplitN(header, " ", 4)
		if len(fields) < 4 {
			return nil, fmt.Errorf("gate: cannot read Git object %q", header)
		}
		kind, name, where := fields[0], fields[1], fields[3]
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || size >= len(rest) {
			return nil, fmt.Errorf("gate: cannot read Git object %q", header)
		}
		content := rest[:size]
		batch = rest[size+1:]
		switch kind {
		case "blob":
			findings = append(findings, s.File(where, []byte(content))...)
		case "tree":
			// Files with the same content are listed only once, so their names
			// come from here.
			names, err := entryNames(content, len(name)/2)
			if err != nil {
				return nil, err
			}
			for _, n := range names {
				findings = append(findings, s.File(path.Join(where, n), nil)...)
			}
		default: // commits and tags
			findings = append(findings, s.Commit(kind+" "+name[:7], []byte(content))...)
		}
	}
	return findings, nil
}

// entryNames returns the names in a Git folder. Each entry is a mode, a space,
// the name, a zero byte and an identifier of idSize bytes.
func entryNames(tree string, idSize int) ([]string, error) {
	var names []string
	for tree != "" {
		entry, rest, ok := strings.Cut(tree, "\x00")
		_, name, ok2 := strings.Cut(entry, " ")
		if !ok || !ok2 || len(rest) < idSize {
			return nil, fmt.Errorf("gate: cannot read a Git folder")
		}
		names = append(names, name)
		tree = rest[idSize:]
	}
	return names, nil
}
