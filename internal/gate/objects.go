package gate

import (
	"encoding/hex"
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
	files, folders := map[string]string{}, map[string]string{} // content by name in Git
	checked := map[string]bool{}                               // files, with the rules that they were checked by
	opened := map[string]bool{}                                // folders, with the path at which they were read
	var places []place
	add := func(commit string, found []Finding) {
		for _, f := range found {
			findings = append(findings, Finding{commit + f.Where, f.What})
		}
	}
	check := func(commit, where, id string) {
		kind := rules(where)
		checked[id+" "+kind] = true
		add(commit, s.File(where, []byte(files[id])))
		if kind != pictures { // compressed pixels, in which a key can turn up by chance
			texts = append(texts, text{commit + s.mask(where), files[id]})
		}
	}
	open := func(commit, where, id string) error {
		opened[id+" "+where] = true
		entries, ids, err := readFolder(folders[id], len(id)/2)
		for i, e := range entries {
			e.name = path.Join(where, e.name)
			if !seen[e] {
				seen[e] = true
				add(commit, s.Name(e.name, e.folder))
			}
			places = append(places, place{commit, e.name, ids[i]})
		}
		return err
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
			files[name] = content
			check(commit, where, name)
		case "tree":
			// Files with the same content are listed only once, so their names
			// come from here. Every change in a folder lists all of it again.
			folders[name] = content
			if err := open(commit, where, name); err != nil {
				return nil, nil, err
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
	// Git lists each file and folder once, at the first path that it finds for
	// its content. Other paths can have other names in them, and call for other
	// rules, such as a copy of a picture outside docs/images. What the server
	// already has is not listed, so it is not checked again.
	for i := 0; i < len(places); i++ {
		p := places[i]
		_, file := files[p.id]
		_, folder := folders[p.id]
		switch {
		case folder && !opened[p.id+" "+p.path]:
			open(p.commit, p.path, p.id) // it was read without an error before
		case file && !checked[p.id+" "+rules(p.path)]:
			check(p.commit, p.path, p.id)
		}
	}
	return findings, texts, nil
}

// place is a path at which a commit, or the staged files, have a file or folder.
type place struct {
	commit, path, id string
}

// entry is a file or folder in a Git folder.
type entry struct {
	name   string
	folder bool
}

// readFolder reads a Git folder. Each entry is a mode, a space, the name, a
// zero byte and the identifier of its content, of idSize bytes. It returns the
// entries and their identifiers, in hexadecimal like Git's names for objects.
func readFolder(tree string, idSize int) ([]entry, []string, error) {
	var entries []entry
	var ids []string
	for tree != "" {
		head, rest, ok := strings.Cut(tree, "\x00")
		mode, name, ok2 := strings.Cut(head, " ")
		if !ok || !ok2 || len(rest) < idSize {
			return nil, nil, fmt.Errorf("gate: cannot read a Git folder")
		}
		entries = append(entries, entry{name, mode == "40000"})
		ids = append(ids, hex.EncodeToString([]byte(rest[:idSize])))
		tree = rest[idSize:]
	}
	return entries, ids, nil
}
