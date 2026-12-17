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

// objects looks for private data in the output of git cat-file --batch. It also
// returns the texts in which to look for keys. Files and folders come after the
// commit that brought them in, if there is one.
func (s *Scanner) objects(batch string) ([]Finding, []text, error) {
	var findings []Finding
	var texts []text
	var commit string
	seen := map[entry]bool{}
	add := func(found []Finding) {
		for _, f := range found {
			findings = append(findings, Finding{commit + f.Where, f.What})
		}
	}
	for batch != "" {
		header, rest, _ := strings.Cut(batch, "\n")
		fields := strings.SplitN(header, " ", 4)
		if len(fields) < 4 {
			return nil, nil, fmt.Errorf("gate: cannot read Git object %q", header)
		}
		kind, name, where := fields[0], fields[1], fields[3]
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || size >= len(rest) {
			return nil, nil, fmt.Errorf("gate: cannot read Git object %q", header)
		}
		content := rest[:size]
		batch = rest[size+1:]
		switch kind {
		case "blob":
			add(s.File(where, []byte(content)))
			texts = append(texts, text{commit + s.mask(where), content})
		case "tree":
			// Files with the same content are listed only once, so their names
			// come from here. Every change in a folder lists all of it again.
			entries, err := readFolder(content, len(name)/2)
			if err != nil {
				return nil, nil, err
			}
			for _, e := range entries {
				e.name = path.Join(where, e.name)
				if !seen[e] {
					seen[e] = true
					add(s.Name(e.name, e.folder))
				}
			}
		default: // commits and tags
			who := kind + " " + name[:7]
			if kind == "commit" {
				commit = who + " "
			}
			findings = append(findings, s.Commit(who, []byte(content))...)
			_, message, _ := strings.Cut(content, "\n\n")
			texts = append(texts, text{who + " message", message})
		}
	}
	return findings, texts, nil
}

// entry is a file or folder in a Git folder.
type entry struct {
	name   string
	folder bool
}

// readFolder reads a Git folder. Each entry is a mode, a space, the name, a
// zero byte and an identifier of idSize bytes.
func readFolder(tree string, idSize int) ([]entry, error) {
	var entries []entry
	for tree != "" {
		head, rest, ok := strings.Cut(tree, "\x00")
		mode, name, ok2 := strings.Cut(head, " ")
		if !ok || !ok2 || len(rest) < idSize {
			return nil, fmt.Errorf("gate: cannot read a Git folder")
		}
		entries = append(entries, entry{name, mode == "40000"})
		tree = rest[idSize:]
	}
	return entries, nil
}
