package gate

import (
	"slices"
	"strings"
	"testing"
)

// Examples that must be refused are put together from parts, so that this file
// passes its own checks.

func report(findings []Finding) []string {
	var lines []string
	for _, f := range findings {
		lines = append(lines, f.String())
	}
	return lines
}

func TestTextFindsWordsThatIdentifyTheUser(t *testing.T) {
	s := NewScanner([]Term{
		{What: "your login name", Text: "jd"},
		{What: "your full name", Text: "Jane Q. Doe"},
		{What: "this Mac's name", Text: "Janes-MacBook-Pro"},
		{What: "a hardware address", Text: "00:00:5e:00:53:7f"},
		{What: "your Flipper's name", Text: "Łukasz"},
	})
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"nothing private", "the quick brown fox", nil},
		{"a long word inside other text", "backup_janes-macbook-pro2", []string{"f:1: this Mac's name"}},
		{"another case and other separators", "JANES MACBOOK_PRO", []string{"f:1: this Mac's name"}},
		{"no separators", "JaneQDoe", []string{"f:1: your full name"}},
		{"a number without its separators", "00005E00537F", []string{"f:1: a hardware address"}},
		{"letters outside the English alphabet", "name: łUKASZ", []string{"f:1: your Flipper's name"}},
		{"a name broken over two lines", "by Jane Q.\nDoe", []string{"f:1: your full name"}},
		{"a short word on its own", "owner: JD", []string{"f:1: your login name"}},
		{"a short word between symbols", "~jd/notes_jd_1", []string{"f:1: your login name"}},
		{"a short word inside other words", "jdk ajd jd2", nil},
		{"the line it is on", "one\r\ntwo\r\njd\r\n", []string{"f:3: your login name"}},
		{"every line once", "jd jd\njd", []string{"f:1: your login name", "f:2: your login name"}},
		{"several kinds, in the order of the text", "Jane Q Doe\njd", []string{"f:1: your full name", "f:2: your login name"}},
		{"a short word by chance in a Go checksum", "h1:" + strings.Repeat("a", 20) + "/jd/" + strings.Repeat("a", 19) + "=", nil},
		{"a short word by chance in an npm checksum", "sha512-" + strings.Repeat("a", 40) + "/jd+" + strings.Repeat("a", 42) + "==", nil},
		{"a short word by chance in an older npm checksum", "sha1-" + strings.Repeat("a", 12) + "/jd/" + strings.Repeat("a", 11) + "=", nil},
		{"a short word that only looks like a checksum", "sha1-jd", []string{"f:1: your login name"}},
		{"a short word on two lines in a row", "jd\njd", []string{"f:1: your login name", "f:2: your login name"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := report(s.Text("f", []byte(c.text))); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestTextFindsAShortNameOfTwoWords(t *testing.T) {
	s := NewScanner([]Term{{What: "your full name", Text: "Bo Li"}})
	for text, found := range map[string]bool{"by Bo Li.": true, "bo_li": true, "BoLi": true, "box lip": false, "abolished": false, "Bo and Li": false, "Li Bo": false, "Bo": false} {
		if got := s.Text("f", []byte(text)) != nil; got != found {
			t.Errorf("%q: found is %v, want %v", text, got, found)
		}
	}
}

// docs/development.md says to list such words in both written forms.
func TestTextFindsWordsWithAccents(t *testing.T) {
	s := NewScanner([]Term{{What: "a name", Text: "Ren\u00e9e"}, {What: "a name", Text: "Rene\u0301e"}})
	for _, text := range []string{"Ren\u00e9e", "Rene\u0301e", "Renee"} {
		if s.Text("f", []byte("by "+text)) == nil {
			t.Errorf("%+q is not found", text)
		}
	}
}

// The end of one word and the beginning of the next can spell a name by chance.
func TestTextKeepsNeighbouringWordsApart(t *testing.T) {
	s := NewScanner([]Term{{What: "your login name", Text: "atest"}})
	for text, found := range map[string]bool{
		"atest": true, "my_atest2": true, "myatest2": true, "a-test": true, "by a.test!": true,
		"a test": false, "a\ntest": false, "data-tests": false, "a-testing": false, "extra-test": false,
	} {
		if got := s.Text("f", []byte(text)) != nil; got != found {
			t.Errorf("%q: found is %v, want %v", text, got, found)
		}
	}
}

// Programs write some characters as codes. The letter of a code would otherwise
// belong to the word after it.
func TestTextReadsEscapeCodes(t *testing.T) {
	s := NewScanner([]Term{{What: "your login name", Text: "jd"}, {What: "this Mac's name", Text: "Jane’s MacBook Pro"}})
	for _, c := range []struct{ name, text, want string }{
		{"a line break in a Go string", `"root /sbin/launchd\njd /bin/sh\n"`, "f:1: your login name"},
		{"a tab", `a\tjd`, "f:1: your login name"},
		{"a carriage return", `a\rjd`, "f:1: your login name"},
		{"a quote", `say \"jd\"`, "f:1: your login name"},
		{"two hexadecimal digits", `\x6ad`, "f:1: your login name"},
		{"three octal digits", `\152d`, "f:1: your login name"},
		{"a quote in a JSON string", `{"host": "Jane\u2019s MacBook Pro"}`, "f:1: this Mac's name"},
		{"a path in a JSON string", `"\/Users\/` + `marlo\/x"`, "f:1: a home folder path"},
		{"a Windows path in a JSON string", `"C:\\Users\\` + `marlo"`, "f:1: a home folder path"},
		{"a path in a web address", `vscode://file%2FUsers%2F` + `marlo%2Fx`, "f:1: a home folder path"},
		{"an email address in a web address", `mailto:marlo%40` + `mail.example.io`, "f:1: an email address"},
		{"an email address in a page", `marlo&#64;` + `mail.example.io`, "f:1: an email address"},
		{"a name in a page", `Jane&rsquo;s MacBook Pro`, "f:1: this Mac's name"},
		{"the line of the text, not of the string", "`a\\nb\\nc`\n`\\x0ajd`", "f:2: your login name"},
		{"half of a character pair", `a\ud83d\ude00jd`, "f:1: your login name"},
		{"a path that only looks like a code", `C:\Users\` + `nina`, "f:1: a home folder path"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := report(s.Text("f", []byte(c.text))); !slices.Equal(got, []string{c.want}) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestTextFindsShortNumbersAsWholeWords(t *testing.T) {
	s := NewScanner([]Term{{What: "a PIN", Text: "4711"}, {What: "a house number", Text: "42"}, {What: "a long number", Text: "1234 5678"}})
	for text, want := range map[string][]string{
		"The PIN is 4711.": {"f:1: a PIN"}, "Teststraße 42": {"f:1: a house number"}, "x12345678x": {"f:1: a long number"}, "147112 and 1042": nil,
	} {
		if got := report(s.Text("f", []byte(text))); !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestFindingsNeverRepeatThePrivateText(t *testing.T) {
	s := NewScanner([]Term{{What: "your full name", Text: "Jane Q. Doe"}})
	got := strings.Join(report(s.Text("f", []byte("written by Jane Q. Doe"))), "\n")
	if got == "" || strings.Contains(strings.ToLower(got), "jane") {
		t.Errorf("got %q, want a finding without the name", got)
	}
}

func TestTextFindsPrivateDetailsOfAnyMac(t *testing.T) {
	s := NewScanner(nil)
	for _, c := range []struct{ name, text, want string }{
		{"a Mac home folder", "open /Users/" + "jane/notes.txt", "a home folder path"},
		{"a home folder in a link", "file:///Users/" + "jane", "a home folder path"},
		{"a Linux home folder", `HOME="/home/` + `jane"`, "a home folder path"},
		{"a Windows home folder", `C:\Users\` + `jane\notes`, "a home folder path"},
		{"an email address", "write to jane.doe+x@" + "mail.example.io!", "an email address"},
		{"a hardware address", "ether a4:83:" + "E7:12:34:56", "a hardware address or card ID"},
		{"a hardware address with dashes", "a4-83-" + "e7-12-34-56", "a hardware address or card ID"},
		{"the ID of a seven-byte card", "UID 04:a2:" + "b3:c4:d5:e6:80", "a hardware address or card ID"},
		{"a home network address", "http://192.168." + "1.20:8080/", "a network address"},
		{"a network address at the end of a sentence", "It was 10.0." + "0.5.", "a network address"},
		{"a public network address", "ping 8.8." + "8.8", "a network address"},
		{"a computer on the local network", "ssh janes-mac" + ".local", "a computer name"},
		{"a computer name in capitals", "JANES-MAC" + ".LOCAL", "a computer name"},
		{"a computer in a web address", "http://Janes-Mac" + ".local:8080/", "a computer name"},
		{"the folder macOS gives one user for temporary files", "/var/" + "folders/ab/xyz123/T", "a temporary folder path"},
		{"another temporary folder", "/private/" + "tmp/session", "a temporary folder path"},
		{"the port of a real Flipper", "/dev/cu.usbmodemflip_" + "Moki1", "a Flipper's name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := report(s.Text("f", []byte("first line\n"+c.text)))
			if want := []string{"f:2: " + c.want}; !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestTextAllowsMadeUpDetails(t *testing.T) {
	s := NewScanner(nil)
	for _, text := range []string{
		"/Users/you/flipper", "/Users/Shared/x", "/Users/<name>/x", "/Users/...", "https://example.com/home/page",
		"Co-Authored-By: Claude <noreply@anthropic.com>", "git clone git@github.com:org/repo", "jane@example.com", "jane@mail.example.org",
		"1234567+jane-codes@users.noreply.github.com", "jane@localhost.invalid", "websocket@v1.8.16", "@types/node@22.1.0",
		"00:00:00:00:00:00", "00:00:5E:00:53:01", "at 12:34:56",
		"127.0.0.1:47800", "0.0.0.0", "192.0.2.1", "198.51.100.7", "203.0.113.9", "version 1.5.1", "v1.2.3.4", "1.2.3.4.5", "999.1.1.1",
		"localhost", "settings.local.json", "a local file",
		"/dev/cu.usbmodemflip_*", "/dev/cu.usbmodemflip_Testname1", "/dev/cu.usbmodemflip_<name>",
	} {
		if got := s.Text("f", []byte(text)); got != nil {
			t.Errorf("%q: got %v, want nothing", text, got)
		}
	}
}

func TestFileRefusesTypesThatOftenHoldPrivateData(t *testing.T) {
	s := NewScanner(nil)
	for _, path := range []string{
		".env", "web/.env.local", ".netrc", "web/.npmrc", "a/.DS_Store", ".claude/settings.local.json",
		"certs/server.pem", "server.key", "cert.p12", "cert.pfx", "Login.KEYCHAIN-DB", "id_ed25519", "keys/id_rsa.pub",
		"debug.log", "cards/office.nfc", "garage.sub", "badge.rfid", "door.ibtn", "cards/office.keys", "stick.u2f",
	} {
		want := []string{path + ": a type of file that is kept out of the repository"}
		if got := report(s.Name(path, false)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", path, got, want)
		}
	}
	for _, path := range []string{
		".gitignore", "go.sum", "internal/device/keys.go", "web/src/environment.ts", "web/dist/.gitkeep", "docs/login.md",
	} {
		if got := s.Name(path, false); got != nil {
			t.Errorf("%s: got %v, want nothing", path, got)
		}
	}
}

func TestFileRefusesBinariesThatNobodyCanRead(t *testing.T) {
	s := NewScanner([]Term{{What: "your full name", Text: "Jane Q. Doe"}})
	binary := []byte("\x89PNG\r\n\x00\x00")
	for _, c := range []struct {
		name, path string
		content    []byte
		want       []string
	}{
		{"a picture", "docs/screen.png", binary, []string{"docs/screen.png: a binary file, which can hide private data"}},
		{"another file among test data", "testdata/tool", binary, []string{"testdata/tool: a binary file, which can hide private data"}},
		{"a recorded response", "testdata/flipper-1.5.1/frame_menu.bin", binary, nil},
		{"a recorded screen", "internal/fakeflipper/frames/home.bin", binary, nil},
		{"a recorded response with a name in it", "testdata/name.bin", []byte("\x00\x00Jane Q. Doe"), []string{"testdata/name.bin:1: your full name"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := report(s.File(c.path, c.content)); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestFileFindsPrivateWordsInNamesWithoutRepeatingThem(t *testing.T) {
	s := NewScanner([]Term{{What: "your full name", Text: "Jane Q. Doe"}, {What: "your login name", Text: "jd"}})
	const path = "docs/jane-q-doe/jd.md"
	got := report(append(s.Name(path, false), s.File(path, []byte("by jd"))...))
	want := []string{
		"docs/***/***: your login name in the file name",
		"docs/***/***: your full name in the file name",
		"docs/***/***:1: your login name",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFileHidesThePathWhenANameIsSpreadOverFolders(t *testing.T) {
	s := NewScanner([]Term{{What: "your full name", Text: "Jane Q. Doe"}})
	got := report(s.Name("jane/q/doe.md", false))
	if want := []string{"***: your full name in the file name"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCommitChecksWhoWhenAndWhat(t *testing.T) {
	s := NewScanner([]Term{{What: "your full name", Text: "Jane Q. Doe"}})
	const (
		github   = "jane-codes <1234567+jane-codes@users.noreply.github.com> 1700000000 +0000"
		older    = "Jane-Codes <jane-codes@users.noreply.github.com> 1700000000 +0000"
		realName = "Jane Q. Doe <1234567+jane-codes@users.noreply.github.com> 1700000000 +0000"
		realMail = "jane-codes <jane.doe@example.com> 1700000000 +0000"
		local    = "jane-codes <1234567+jane-codes@users.noreply.github.com> 1700000000 -0330"
	)
	for _, c := range []struct {
		name, raw string
		want      []string
	}{
		{"a GitHub user name and no-reply address", "tree 12\nparent 34\nauthor " + github + "\ncommitter " + github + "\n\nfeat: add keys\n", nil},
		{"the older form of that address", "author " + older + "\ncommitter " + older + "\n\nfeat: add keys\n", nil},
		{"a real name", "author " + realName + "\ncommitter " + github + "\n\nfeat: add keys\n",
			[]string{"c author: a name that is not the GitHub user name"}},
		{"a real address", "author " + github + "\ncommitter " + realMail + "\n\nfeat: add keys\n",
			[]string{"c committer: an email address that is not GitHub's no-reply address"}},
		{"no address at all", "author Jane Q. Doe\ncommitter " + github + "\n\nfeat: add keys\n",
			[]string{"c author: an email address that is not GitHub's no-reply address", "c author: your time zone"}},
		{"a local time zone", "author " + local + "\ncommitter " + github + "\n\nfeat: add keys\n",
			[]string{"c author: your time zone"}},
		{"a personal tag", "object 12\ntype commit\ntag v1\ntagger " + realName + "\n\nVersion 1\n",
			[]string{"c tagger: a name that is not the GitHub user name"}},
		{"a private word in the message", "author " + github + "\ncommitter " + github + "\n\nfix: keys\n\nFound by Jane Q. Doe\n",
			[]string{"c message:3: your full name"}},
		{"a signed commit", "author " + github + "\ncommitter " + github + "\ngpgsig -----BEGIN SSH SIGNATURE-----\n U1NI\n -----END SSH SIGNATURE-----\n\nfix: keys\n",
			[]string{"c: a signature, which shows whose key made it"}},
		{"a signed tag", "object 12\ntagger " + github + "\n\nVersion 1\n-----BEGIN PGP SIGNATURE-----\nU1NI\n-----END PGP SIGNATURE-----\n",
			[]string{"c: a signature, which shows whose key made it"}},
		{"the word author in a message", "author " + github + "\ncommitter " + github + "\n\nfix: keys\n\nauthor of the idea: someone\n", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := report(s.Commit("c", []byte(c.raw))); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
