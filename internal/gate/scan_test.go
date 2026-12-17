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

// The search goes on one letter after a place where the words did not fit.
func TestTextFindsAWordRightAfterAFalseStart(t *testing.T) {
	s := NewScanner([]Term{{What: "a name", Text: "anana"}})
	if s.Text("f", []byte("an anana")) == nil {
		t.Error("anana is not found in \"an anana\"")
	}
}

// A word of four letters counts only as a whole word, however many bytes it has.
func TestTextCountsLettersNotBytes(t *testing.T) {
	s := NewScanner([]Term{{What: "a name", Text: "J\u00f6rg"}})
	for text, found := range map[string]bool{"by J\u00f6rg.": true, "J\u00f6rgen": false} {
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
		{"a code inside a code, as in JSON in a Go string", `"{\"ps\":\"root\\njd /bin/x\"}"`, "f:1: your login name"},
		{"a colour code", "\x1b[1m" + "jd\x1b[0m", "f:1: your login name"},
		{"a colour code written as a code", `\x1b[1;32mjd\x1b[0m`, "f:1: your login name"},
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
		{"the serial number of a real Flipper", `SerialNumber: "flip_` + `Moki"`, "a Flipper's name"},
		{"a Flipper with a name of two letters", `SerialNumber: "flip_` + `Mo"`, "a Flipper's name"},
		{"the name in a console answer", "hardware_name                 : " + "Moki\r", "a Flipper's name"},
		{"the name in a binary answer", "\x0dhardware.name\x12\x04" + "Moki", "a Flipper's name"},
		{"the name in JSON", `{"hardware_name":"` + `Moki"}`, "a Flipper's name"},
		{"the name in YAML", "hardware_name: " + "Moki", "a Flipper's name"},
		{"the name in quotes in YAML", "hardware_name: '" + "moki'", "a Flipper's name"},
		{"the hardware ID in a console answer", "hardware_uid                  : 5A17C3E2" + "9B804D61\r", "a Flipper's hardware ID or Bluetooth address"},
		{"the hardware ID in a binary answer", "\x0chardware.uid\x12\x105A17C3E2" + "9B804D610", "a Flipper's hardware ID or Bluetooth address"},
		{"the Bluetooth address in a console answer", "radio_ble_mac                 : 80E126" + "5A17C3\r", "a Flipper's hardware ID or Bluetooth address"},
		{"a saved card", "Filetype: Flipper " + "NFC device", "a card, key or remote saved on a Flipper"},
		{"a saved badge", "Filetype: Flipper " + "RFID key", "a card, key or remote saved on a Flipper"},
		{"a saved contact key", "Filetype: Flipper " + "iButton key", "a card, key or remote saved on a Flipper"},
		{"a saved remote", "Filetype: Flipper " + "SubGhz Key File", "a card, key or remote saved on a Flipper"},
		{"a saved security key", "Filetype: Flipper " + "U2F Device Key File", "a card, key or remote saved on a Flipper"},
		{"the ID of a four-byte card", "UID: 04 A2 " + "B3 C4", "a hardware address or card ID"},
		{"the ID of a card without spaces", "uid: 04a2" + "b3c4d5e680", "a hardware address or card ID"},
		{"a hardware address as arp prints it", "at a4:83:e7:" + "1:2:3 on en0", "a hardware address or card ID"},
		{"a home folder after a backtick", "run `/home/" + "marlo/flipper`", "a home folder path"},
		{"a Linux home folder in a link", "see file:///home/" + "marlo", "a home folder path"},
		{"a home folder in a list", "[a,/home/" + "marlo]", "a home folder path"},
		{"a version 6 address", "TCP [2a02:8071:aaaa:1:99:" + "88:77:66]:443", "a network address"},
		{"a version 6 address of a home network", "inet6 fd12:3456:" + ":17 prefixlen 64", "a network address"},
		{"a version 6 address made from a hardware address", "fe80::a683:e7ff:" + "fe12:3456%en0", "a network address"},
		{"an address next to the first one of a private range", "ping 192.168." + "0.1", "a network address"},
		{"a version 6 address next to the first one of a private range", "ping fc00:" + ":1", "a network address"},
		{"a version 6 address before a colon", "ping6: server 2a02:8071:aaaa:1:99:" + "88:77:66: no route to host", "a network address"},
		{"a version 6 address after a label", "ip:2a02:8071:aaaa:1:99:" + "88:77:66", "a network address"},
		{"a version 6 address before a port", "listening on 2a02:8071:aaaa:1:99:" + "88:77:66:443", "a network address"},
		{"a computer at a router", "ssh marlos-nas" + ".lan", "a computer name"},
		{"a computer at a Fritzbox", "http://marlos-nas" + ".fritz.box/", "a computer name"},
		{"a computer in a home network", "nas" + ".home.arpa", "a computer name"},
		{"a computer in a Tailscale network", "marlos-mac.tail1a2b" + ".ts.net", "a computer name"},
		{"a picture inside a document", "![x](data:image/png;base64," + "iVBORw0KGgo=)", "an embedded file, which can hide private data"},
		{"a time in a Go test report", `{"Time":"2026-12-17T10:20:30.123+` + `09:00"}`, "a local time, which shows your time zone"},
		{"a date from git log", "Date:   Fri Dec 18 02:59:16 2026 +" + "0900", "a local time, which shows your time zone"},
		{"a short date from git log", "2026-12-18 02:59:16 -" + "0330", "a local time, which shows your time zone"},
		{"a time in a time zone more than ten hours ahead", "2026-12-18 02:59:16 +" + "1300", "a local time, which shows your time zone"},
		{"a time as JavaScript prints it", "Thu Dec 17 2026 10:20:30 GMT+" + "0900 (Japan Standard Time)", "a local time, which shows your time zone"},
		{"a real name next to a GitHub address", "Co-authored-by: Jane Q. Doe <1234567+jane-codes@users.noreply.github.com>", "a name that is not the GitHub user name"},
		{"a real name in another trailer", "Reviewed-by: Jane Q. Doe <1234567+jane-codes@users.noreply.github.com>", "a name that is not the GitHub user name"},
		{"a real name in an indented trailer, as git log shows it", "    Co-authored-by: Jane Q. Doe <1234567+jane-codes@users.noreply.github.com>", "a name that is not the GitHub user name"},
		{"an email address in capitals", "JANE.DOE@MAIL." + "EXAMPLE.IO", "an email address"},
		{"an address at a name that ends in example.com", "jane@my" + "example.com", "an email address"},
		{"an address at a name that ends in github.com", "jane@not" + "github.com", "an email address"},
		{"an address that begins like a no-reply address", "jane@" + "users.noreply.github.community", "an email address"},
		{"a home folder whose name begins with you", "/Users/" + "yousef/x", "a home folder path"},
		{"a home network address that begins like a documentation address", "ping 2001:16b8:aaaa:" + ":1", "a network address"},
		{"an address next to those of the computer itself", "ping 126.1." + "2.3", "a network address"},
		{"an address of a network that ends in .0.0", "route 10.20." + "0.0", "a network address"},
		{"a hardware address next to the documentation range", "ether 00:00:5e:" + "12:34:56", "a hardware address or card ID"},
		{"a hardware ID that begins with zeros", "hardware_uid                  : 00A17C3E" + "29B804D6\r", "a Flipper's hardware ID or Bluetooth address"},
		{"the Bluetooth address in a binary answer", "\x0dradio.ble.mac\x12\x0c80E126" + "5A17C3", "a Flipper's hardware ID or Bluetooth address"},
		{"a PDF inside a document", "data:application/pdf;base64," + "JVBERi0xLjQK", "an embedded file, which can hide private data"},
		{"another temporary folder of macOS", "/private/" + "var/db/x", "a temporary folder path"},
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
		"Signed-off-by: jane-codes <1234567+jane-codes@users.noreply.github.com>",
		"1234567+jane-codes@users.noreply.github.com", "jane@localhost.invalid", "websocket@v1.8.16", "@types/node@22.1.0",
		"00:00:00:00:00:00", "00:00:5E:00:53:01", "at 12:34:56",
		"127.0.0.1:47800", "0.0.0.0", "192.0.2.1", "198.51.100.7", "203.0.113.9", "version 1.5.1", "v1.2.3.4", "1.2.3.4.5", "999.1.1.1",
		"localhost", "settings.local.json", "a local file",
		"/dev/cu.usbmodemflip_*", "/dev/cu.usbmodemflip_Testname1", "/dev/cu.usbmodemflip_<name>",
		`SerialNumber: "flip_Testname"`, `CutPrefix(serial, "flip_")`, "flip_<name>", "flip_card",
		"hardware_name                 : Testname\r", "\x0dhardware_name\x12\x08Testname7", "case \"hardware_name\":\n\t\tname = value", "{ hardware_name: string }",
		`{"hardware_name": "Testname"}`, "hardware_name: Testname", `"hardware_name : " + name`,
		"hardware_uid                  : 0000000000000000\r", "\x0chardware_uid\x12\x1000000000000000007", "radio_ble_mac                 : 000000000000\r",
		"hardware_uid, hardware_timestamp and radio_ble_mac", "UID: 00 00 00 00", "uid: 501", "0:0:0:0:0:0",
		"/home/you/flipper", "first\n/home/you/flipper", `C:\Users\you\x`, "It is in /Users/you.", "${base}/home/page",
		"[::1]:47800", "::", "ff02::fb", "2001:db8::17", "2001:db8:1:2:3:4:5:6", "fe80::1%lo0", "a::before { color: red }", ".face::after { color: red }", "2001:db8::200:5eff:fe00:5301", "a::-webkit-scrollbar", "x[::2]", "ip:2001:db8::17", "2001:db8:1:2:3:4:5:6:443", "fe80::1: no route",
		"jane@mail.test", "ether 00:00:5e:00:53:01 media", "fe80::aa:bbff:1234:5678%en0", "./home/page.md", "~/home/notes",
		"192.168.0.0/16", "172.16.0.0/12", `netip.MustParsePrefix("fc00::/7")`, "flip_X = matrix @ flip_Y", "--ratio: 1:2:3:4:5:6",
		"t.In(time.Local)", "t.Local()", "storage.local.get", "http://fritz.box/",
		"Chrome/143.0.0.0 Safari/537.36", "255.255.255.0", `srcset="icon@2x.png 2x"`,
		`"data:image/png;base64," + picture`, "data:image/svg+xml,%3Csvg%3E",
		"2026-12-17T10:20:30Z", "2026-12-17T10:20:30+00:00", "Fri Dec 18 02:59:16 2026 +0000", "2006-01-02T15:04:05-07:00", "Mon Jan 2 15:04:05 2006 -0700",
		"Thu Dec 17 2026 10:20:30 GMT+0000 (Coordinated Universal Time)",
		"best from 00:01:10-00:02:30.", "Night run: 22:00:00-06:30:00", "09:00:00-17:00",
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
		"certs/server.pem", "server.key", "cert.p12", "cert.pfx", "Login.KEYCHAIN-DB", "login.keychain", "id_ed25519", "id_ecdsa", "keys/id_rsa.pub",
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
		{"a picture", "docs/screen.png", binary, []string{"docs/screen.png: a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"}},
		{"another file among test data", "testdata/tool", binary, []string{"testdata/tool: a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"}},
		{"a file in a folder whose name only ends in testdata", "mytestdata/x.bin", binary, []string{"mytestdata/x.bin: a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"}},
		{"a picture whose name has .bin in it", "testdata/x.bin.png", binary, []string{"testdata/x.bin.png: a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"}},
		{"an icon, which begins with a zero byte", "web/favicon.ico", []byte("\x00\x00\x01\x00"), []string{"web/favicon.ico: a binary file, which can hide private data. Pictures are accepted as docs/images/<name>.png"}},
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
		{"a tag whose first name was private", "object 12\ntype commit\ntag jane-q-doe-1\ntagger " + github + "\n\nVersion 1\n",
			[]string{"c name:1: your full name"}},
		{"a private word in the message", "author " + github + "\ncommitter " + github + "\n\nfix: keys\n\nFound by Jane Q. Doe\n",
			[]string{"c message:3: your full name"}},
		{"a signed commit", "author " + github + "\ncommitter " + github + "\ngpgsig -----BEGIN SSH SIGNATURE-----\n U1NI\n -----END SSH SIGNATURE-----\n\nfix: keys\n",
			[]string{"c: a signature, which shows whose key made it"}},
		{"a signed tag", "object 12\ntagger " + github + "\n\nVersion 1\n-----BEGIN PGP SIGNATURE-----\nU1NI\n-----END PGP SIGNATURE-----\n",
			[]string{"c: a signature, which shows whose key made it"}},
		{"a commit signed with S/MIME", "author " + github + "\ncommitter " + github + "\ngpgsig -----BEGIN SIGNED MESSAGE-----\n MIIB\n -----END SIGNED MESSAGE-----\n\nfix: keys\n",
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
