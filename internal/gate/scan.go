// Package gate refuses commits that hold secrets, personal data or untested code.
package gate

import (
	"bytes"
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Finding says where something private is and what kind of thing it is. It
// never holds the private text itself, because findings are printed.
type Finding struct {
	Where string // such as docs/plan.md:12
	What  string // such as "an email address"
}

func (f Finding) String() string { return f.Where + ": " + f.What }

// Term is a word or number that identifies the user or this Mac.
type Term struct {
	What string
	Text string
}

// Scanner looks for private data.
type Scanner struct {
	terms []term
}

// term is a Term prepared for searching. Case and separators do not matter, so
// Janes-MacBook also finds janes_macbook.
type term struct {
	what   string
	joined string   // all its letters and digits
	words  []string // set if it is so short that it only counts as whole words
}

func NewScanner(terms []Term) *Scanner {
	s := &Scanner{}
	for _, t := range terms {
		words, joined := split([]byte(t.Text))
		switch n := utf8.RuneCountInString(joined); {
		case n < 2, n < 5 && !strings.ContainsFunc(joined, unicode.IsLetter):
			// One letter or a short number identifies nobody and is everywhere.
		case n < 5:
			short := term{what: t.What, joined: joined}
			for _, w := range words {
				short.words = append(short.words, w.text)
			}
			s.terms = append(s.terms, short)
		default:
			s.terms = append(s.terms, term{what: t.What, joined: joined})
		}
	}
	return s
}

// Checksums in go.sum and package-lock.json are random text in which a short
// word can turn up by chance.
var checksum = regexp.MustCompile(`(?:h1:|sha\d+-)[A-Za-z0-9+/]{27,}=*`)

var (
	// Keys, logins, logs, and cards or remotes saved on a Flipper.
	privateFile = regexp.MustCompile(`(?i)(?:^|/)(?:\.env(?:\..+)?|\.netrc|\.npmrc|\.DS_Store|settings\.local\.json|id_(?:rsa|dsa|ecdsa|ed25519)(?:\..+)?|.+\.(?:pem|key|p12|pfx|keychain|keychain-db|log|nfc|rfid|sub|ibtn))$`)
	// Recorded responses and screens of the made-up Flipper.
	recording = regexp.MustCompile(`(?:^|/)(?:testdata|frames)/.+\.bin$`)
)

// File looks for private data in a file's name and content.
func (s *Scanner) File(path string, content []byte) []Finding {
	var findings []Finding
	shown := s.mask(path)
	for _, f := range s.Text("", []byte(path)) {
		findings = append(findings, Finding{shown, f.What + " in the file name"})
	}
	if privateFile.MatchString(path) {
		findings = append(findings, Finding{shown, "a type of file that is kept out of the repository"})
	}
	if bytes.IndexByte(content, 0) >= 0 && !recording.MatchString(path) {
		findings = append(findings, Finding{shown, "a binary file, which can hide private data"})
	}
	return append(findings, s.Text(shown, content)...)
}

// mask hides the parts of a path that hold private words.
func (s *Scanner) mask(path string) string {
	if s.Text("", []byte(path)) == nil {
		return path
	}
	parts := strings.Split(path, "/")
	found := false
	for i, part := range parts {
		if s.Text("", []byte(part)) != nil {
			parts[i], found = "***", true
		}
	}
	if !found {
		return "***" // a name spread over several folders
	}
	return strings.Join(parts, "/")
}

var signature = regexp.MustCompile(`-----BEGIN (?:PGP SIGNATURE|SSH SIGNATURE|SIGNED MESSAGE)-----`)

// Commit looks for private data in a raw Git commit or tag.
func (s *Scanner) Commit(where string, raw []byte) []Finding {
	var findings []Finding
	header, message, _ := strings.Cut(string(raw), "\n\n")
	for line := range strings.SplitSeq(header, "\n") {
		switch role, person, _ := strings.Cut(line, " "); role {
		case "author", "committer", "tagger":
			findings = append(findings, Identity(where+" "+role, person)...)
		}
	}
	if signature.Match(raw) {
		findings = append(findings, Finding{where, "a signature, which shows whose key made it"})
	}
	return append(findings, s.Text(where+" message", []byte(message))...)
}

const timeZone = "your time zone"

// Identity checks a person as Git records them: Name <address> 1700000000 +0000.
//
// A GitHub user name with GitHub's no-reply address is public and may be on
// every commit. A real name, a real address and a time zone may not.
func Identity(where, person string) []Finding {
	var findings []Finding
	name, rest, _ := strings.Cut(person, " <")
	email, _, _ := strings.Cut(rest, ">")
	if login, ok := githubLogin(email); !ok {
		findings = append(findings, Finding{where, "an email address that is not GitHub's no-reply address"})
	} else if !strings.EqualFold(name, login) {
		findings = append(findings, Finding{where, "a name that is not the GitHub user name"})
	}
	if !strings.HasSuffix(person, " +0000") {
		findings = append(findings, Finding{where, timeZone})
	}
	return findings
}

var noReplyAddress = regexp.MustCompile(`^(?:\d+\+)?([A-Za-z0-9-]+)@users\.noreply\.github\.com$`)

// githubLogin returns the user name in one of GitHub's no-reply addresses.
func githubLogin(email string) (login string, ok bool) {
	m := noReplyAddress.FindStringSubmatch(email)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// Text looks for private data in text. Each kind is reported once per line.
func (s *Scanner) Text(where string, text []byte) []Finding {
	var hits []hit
	words, joined := split(checksum.ReplaceAll(text, []byte(" ")))
	for _, t := range s.terms {
		for _, w := range t.find(words, joined) {
			hits = append(hits, hit{w.line, t.what})
		}
	}
	for _, p := range patterns {
		for _, at := range p.find.FindAllIndex(text, -1) {
			if !p.madeUp(string(text[at[0]:at[1]])) {
				// Counted to the end of the match, which can begin with a line break.
				hits = append(hits, hit{1 + bytes.Count(text[:at[1]], []byte("\n")), p.what})
			}
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(a.line, b.line) })
	var findings []Finding
	seen := map[hit]bool{}
	for _, h := range hits {
		if !seen[h] {
			seen[h] = true
			findings = append(findings, Finding{where + ":" + strconv.Itoa(h.line), h.what})
		}
	}
	return findings
}

type hit struct {
	line int
	what string
}

// find returns the words at which t begins.
func (t term) find(words []word, joined string) []word {
	var found []word
	if t.words != nil {
		for i, w := range words {
			if w.text == t.joined || startsWith(words[i:], t.words) {
				found = append(found, w)
			}
		}
		return found
	}
	for from := 0; ; {
		i := strings.Index(joined[from:], t.joined)
		if i < 0 {
			return found
		}
		at := from + i
		next, _ := slices.BinarySearchFunc(words, at+1, func(w word, pos int) int { return cmp.Compare(w.start, pos) })
		found = append(found, words[next-1])
		from = at + len(t.joined)
	}
}

func startsWith(words []word, want []string) bool {
	if len(words) < len(want) {
		return false
	}
	for i, w := range want {
		if words[i].text != w {
			return false
		}
	}
	return true
}

// word is a run of letters and digits in lower case.
type word struct {
	text  string
	start int // position in the joined text
	line  int
}

// split returns the words in text, and all of them joined together.
func split(text []byte) (words []word, joined string) {
	lower := strings.ToLower(string(text))
	var all strings.Builder
	line, begin := 1, -1
	end := func(i int) {
		if begin >= 0 {
			words = append(words, word{lower[begin:i], all.Len(), line})
			all.WriteString(lower[begin:i])
			begin = -1
		}
	}
	for i, r := range lower {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if begin < 0 {
				begin = i
			}
			continue
		}
		end(i)
		if r == '\n' {
			line++
		}
	}
	end(len(lower))
	return words, all.String()
}
