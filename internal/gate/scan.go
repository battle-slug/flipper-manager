// Package gate refuses commits that hold secrets, personal data or untested code.
package gate

import (
	"bytes"
	"cmp"
	"html"
	"net/url"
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
	terms  []term
	owners []string // email addresses of those who made the first commits
}

// term is a Term prepared for searching. Case and separators do not matter, so
// Janes-MacBook also finds janes_macbook.
type term struct {
	what   string
	joined string   // all its letters and digits
	words  []string // set if it is so short that it only counts as whole words
	single bool     // whether it is one word
}

func NewScanner(terms []Term) *Scanner {
	s := &Scanner{}
	for _, t := range terms {
		words, joined := split([]byte(t.Text))
		next := term{what: t.What, joined: joined, single: len(words) == 1}
		if utf8.RuneCountInString(joined) < 5 {
			for _, w := range words {
				next.words = append(next.words, w.text)
			}
		}
		s.terms = append(s.terms, next)
	}
	return s
}

// Checksums in go.sum and package-lock.json are random text in which a short
// word can turn up by chance.
var checksum = regexp.MustCompile(`(?:h1:|sha\d+-)[A-Za-z0-9+/]{27,}=*`)

var (
	// Keys, logins, logs, and cards or remotes saved on a Flipper.
	privateFile = regexp.MustCompile(`(?i)(?:^|/)(?:\.env(?:\..+)?|\.netrc|\.npmrc|\.DS_Store|settings\.local\.json|id_(?:rsa|dsa|ecdsa|ed25519)(?:\..+)?|.+\.(?:pem|key|p12|pfx|keychain|keychain-db|log|nfc|keys|rfid|sub|ibtn|u2f))$`)
	// Recorded responses and screens of the made-up Flipper.
	recording = regexp.MustCompile(`(?:^|/)(?:testdata|frames)/.+\.bin$`)
)

// Name looks for private data in the path of a file or folder.
func (s *Scanner) Name(path string, folder bool) []Finding {
	var findings []Finding
	for _, f := range s.Text("", []byte(path)) {
		findings = append(findings, Finding{s.mask(path), f.What + " in the file name"})
	}
	if !folder && privateFile.MatchString(path) {
		findings = append(findings, Finding{s.mask(path), "a type of file that is kept out of the repository"})
	}
	return findings
}

// Kinds of files that rules of their own apply to, by where they are.
const (
	pictures   = "pictures"
	recordings = "recordings"
	others     = "others"
)

// rules returns the kind of file that the rules for a path treat it as.
func rules(path string) string {
	switch {
	case picture.MatchString(path):
		return pictures
	case recording.MatchString(path):
		return recordings
	}
	return others
}

// File looks for private data in the content of a file.
func (s *Scanner) File(path string, content []byte) []Finding {
	var findings []Finding
	shown := s.mask(path)
	switch rules(path) {
	case pictures:
		// Compressed pixels can spell any word by chance, so they are not read as
		// text. People look at the picture instead.
		if problem := s.checkPicture(content); problem != "" {
			findings = append(findings, Finding{shown, problem})
		}
		return findings
	case others:
		if bytes.IndexByte(content, 0) >= 0 {
			findings = append(findings, Finding{shown, "a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"})
		}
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
		switch key, value, _ := strings.Cut(line, " "); key {
		case "author", "committer", "tagger":
			findings = append(findings, s.Identity(where+" "+key, value)...)
		case "tag": // the name it was made with, which it keeps when it is renamed
			findings = append(findings, s.Text(where+" name", []byte(value))...)
		}
	}
	if signature.Match(raw) {
		findings = append(findings, Finding{where, "a signature, which shows whose key made it"})
	}
	return append(findings, s.Text(where+" message", []byte(message))...)
}

const realName = "a name that is not the GitHub user name"

// Identity checks a person as Git records them: Name <address> 1700000000 +0000.
//
// The GitHub user name that started this repository is public and may be on
// every commit, with GitHub's no-reply address. A real name, a real address, a
// time zone and the link to another account may not.
func (s *Scanner) Identity(where, person string) []Finding {
	var findings []Finding
	name, rest, _ := strings.Cut(person, " <")
	email, _, _ := strings.Cut(rest, ">")
	if login, ok := githubLogin(email); !ok {
		findings = append(findings, Finding{where, "an email address that is not GitHub's no-reply address"})
	} else if !strings.EqualFold(name, login) {
		findings = append(findings, Finding{where, realName})
	} else if !s.started(login) {
		findings = append(findings, Finding{where, "a GitHub account that did not start this repository"})
	}
	if !strings.HasSuffix(person, " +0000") {
		findings = append(findings, Finding{where, "your time zone"})
	}
	return findings
}

// started returns whether a GitHub user made one of the first commits. Before
// there is any, everybody may make it.
func (s *Scanner) started(login string) bool {
	return len(s.owners) == 0 || slices.ContainsFunc(s.owners, func(address string) bool {
		owner, _ := githubLogin(address)
		return strings.EqualFold(owner, login)
	})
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
	hits := s.search(text)
	for range 2 { // a code can stand inside another, as in JSON in a Go string
		plain := decode(text)
		if bytes.Equal(plain, text) {
			break
		}
		text = plain
		hits = append(hits, s.search(text)...)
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

// code is a character that is written as a code in source text, in a web
// address or in a page, or a code that colours the text in a terminal.
var code = regexp.MustCompile(`\\(?:[ntr/\\]|x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|[0-3][0-7]{2})|%[0-9A-Fa-f]{2}|&#?\w+;|\x1b\[[0-?]*[@-~]`)

// decode replaces codes with the characters that they stand for. A line break
// becomes a space, so that every line keeps its number.
func decode(text []byte) []byte {
	return code.ReplaceAllFunc(text, func(c []byte) []byte {
		var plain string
		switch {
		case c[0] == '\x1b':
			plain = " "
		case c[0] == '%':
			plain, _ = url.PathUnescape(string(c))
		case c[0] == '&':
			plain = html.UnescapeString(string(c))
		case c[1] == '/':
			plain = "/"
		default:
			plain, _ = strconv.Unquote(`"` + string(c) + `"`) // half of a character pair has no meaning
		}
		if plain == "" || plain == "\n" {
			plain = " "
		}
		return []byte(plain)
	})
}

// hit is a line that holds something private.
type hit struct {
	line int
	what string
}

func (s *Scanner) search(text []byte) []hit {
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
	return hits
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
		if match := wordsIn(words, at, at+len(t.joined)); !t.single || len(match) == 1 || connected(match, t.joined) {
			found = append(found, match[0])
		}
		from = at + 1
	}
}

// wordsIn returns the words that a part of the joined text belongs to.
func wordsIn(words []word, from, to int) []word {
	before := func(w word, pos int) int { return cmp.Compare(w.start, pos) }
	first, _ := slices.BinarySearchFunc(words, from+1, before)
	last, _ := slices.BinarySearchFunc(words, to, before)
	return words[first-1 : last]
}

// connected returns whether words are exactly the text, without a space or line
// break between them, such as jane-doe. Otherwise they only meet by chance.
func connected(words []word, text string) bool {
	var all strings.Builder
	for i, w := range words {
		if i > 0 && w.spaced {
			return false
		}
		all.WriteString(w.text)
	}
	return all.String() == text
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
	text   string
	start  int // position in the joined text
	line   int
	spaced bool // whether a space or line break comes before it
}

// split returns the words in text, and all of them joined together.
func split(text []byte) (words []word, joined string) {
	lower := strings.ToLower(string(text))
	var all strings.Builder
	line, begin, spaced := 1, -1, false
	end := func(i int) {
		if begin >= 0 {
			words = append(words, word{lower[begin:i], all.Len(), line, spaced})
			all.WriteString(lower[begin:i])
			begin, spaced = -1, false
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
		spaced = spaced || unicode.IsSpace(r)
		if r == '\n' {
			line++
		}
	}
	end(len(lower))
	return words, all.String()
}
