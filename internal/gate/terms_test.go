package gate

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// A made-up Mac with a made-up user.
func testMac() map[string]string {
	return map[string]string{
		"id -un":                     "jd\n",
		"id -F":                      "Jane Q. Doe\n",
		"scutil --get ComputerName":  "Jane’s MacBook Pro\n",
		"scutil --get LocalHostName": "Janes-MacBook-Pro\n",
		"ioreg -rd1 -c IOPlatformExpertDevice": `+-o Test1,1  <class IOPlatformExpertDevice>
    {
      "IOPlatformUUID" = "11111111-2222-3333-4444-555555555555"
      "IOPlatformSerialNumber" = "TESTSERIAL"
    }
`,
		"ifconfig -a": "lo0: flags=8049<UP,LOOPBACK> mtu 16384\n\tinet 127.0.0.1 netmask 0xff000000\n\tinet6 ::1 prefixlen 128\n\tinet6 fe80::1%lo0 prefixlen 64\n" +
			"en0: flags=8863<UP,BROADCAST> mtu 1500\n\tether 00:00:5e:00:53:7f\n\tinet6 fe80::53:7f%en0 prefixlen 64 secured\n\tinet6 2001:db8::17 prefixlen 64 autoconf\n\tinet 192.0.2.17 netmask 0xffffff00\n",
		"git config --global --default  --get user.name":       "jane-codes\n",
		"git config --global --default  --get user.email":      "1234567+jane-codes@users.noreply.github.com\n",
		"git config --global --default  --get user.signingkey": "TEST KEY\n",
		"ls /dev": "cu.Bluetooth-Incoming-Port\ncu.usbmodemflip_Testname1\ntty.usbmodemflip_Testname1\n",
	}
}

func answer(mac map[string]string) Run {
	return func(name string, args ...string) (string, error) {
		out, ok := mac[strings.Join(append([]string{name}, args...), " ")]
		if !ok {
			return "", errors.New("exit status 1")
		}
		return out, nil
	}
}

func TestLocalTermsAsksTheMacWhatIdentifiesItsUser(t *testing.T) {
	got, err := LocalTerms(answer(testMac()))
	if err != nil {
		t.Fatal(err)
	}
	want := []Term{
		{"your login name", "jd"},
		{"your full name", "Jane Q. Doe"},
		{"this Mac's name", "Jane’s MacBook Pro"},
		{"this Mac's name", "Janes-MacBook-Pro"},
		{"this Mac's serial number", "TESTSERIAL"},
		{"this Mac's hardware ID", "11111111-2222-3333-4444-555555555555"},
		{"a hardware address of this Mac", "00:00:5e:00:53:7f"},
		{"a network address of this Mac", "2001:db8::17"},
		{"your Git signing key", "TEST KEY"},
		{"your Flipper's name", "Testname"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestLocalTermsTreatsARealGitIdentityAsPrivate(t *testing.T) {
	const name, email = "git config --global --default  --get user.name", "git config --global --default  --get user.email"
	for _, c := range []struct {
		about, name, email string
		want               []Term
	}{
		{"a GitHub identity is public", "Jane-Codes", "1234567+jane-codes@users.noreply.github.com", nil},
		{"a real name with a GitHub address", "Jane Q. Doe", "1234567+jane-codes@users.noreply.github.com",
			[]Term{{"your Git name", "Jane Q. Doe"}}},
		{"a real name and address", "Jane Q. Doe", "jane.doe@example.com",
			[]Term{{"your Git name", "Jane Q. Doe"}, {"your Git email address", "jane.doe@example.com"}, {"part of your Git email address", "jane.doe"}}},
		{"an address whose first part is an ordinary word", "Jane Q. Doe", "me@example.com",
			[]Term{{"your Git name", "Jane Q. Doe"}, {"your Git email address", "me@example.com"}}},
	} {
		mac := testMac()
		mac[name], mac[email] = c.name+"\n", c.email+"\n"
		terms, err := LocalTerms(answer(mac))
		if err != nil {
			t.Fatal(err)
		}
		got := slices.DeleteFunc(terms, func(t Term) bool {
			return !strings.Contains(t.What, "Git name") && !strings.Contains(t.What, "Git email")
		})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.about, got, c.want)
		}
	}
}

func TestLocalTermsAcceptsWhatAMacMayNotHave(t *testing.T) {
	mac := testMac()
	mac["id -F"] = "\n"
	mac["ls /dev"] = "null\n"
	for _, key := range []string{"name", "email", "signingkey"} {
		mac["git config --global --default  --get user."+key] = "\n"
	}
	got, err := LocalTerms(answer(mac))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 7 {
		t.Errorf("got %d terms %q, want the 7 that every Mac has", len(got), got)
	}
}

func TestLocalTermsRefusesToGuess(t *testing.T) {
	for command := range testMac() {
		mac := testMac()
		delete(mac, command)
		if _, err := LocalTerms(answer(mac)); err == nil || !strings.Contains(err.Error(), command) {
			t.Errorf("%s fails: got error %v, want one that names the command", command, err)
		}
	}
	for _, command := range []string{"id -un", "scutil --get ComputerName", "scutil --get LocalHostName", "ioreg -rd1 -c IOPlatformExpertDevice", "ifconfig -a"} {
		mac := testMac()
		mac[command] = "something unexpected\n"
		if command == "id -un" || strings.HasPrefix(command, "scutil") {
			mac[command] = "\n"
		}
		if _, err := LocalTerms(answer(mac)); err == nil || !strings.Contains(err.Error(), command) {
			t.Errorf("%s says nothing useful: got error %v, want one that names the command", command, err)
		}
	}
}

func TestLocalTermsWorksOnThisMac(t *testing.T) {
	terms, err := LocalTerms(RunCommand)
	if err != nil {
		t.Fatal(err)
	}
	// The terms are private, so only their number may be shown.
	if len(terms) < 7 {
		t.Errorf("got %d terms, want at least 7", len(terms))
	}
}

// macOS adds one digit to the name, which can itself contain digits.
func TestLocalTermsFindsAFlipperWhoseNameHasDigits(t *testing.T) {
	mac := testMac()
	mac["ls /dev"] = "cu.usbmodemflip_" + "T3stn4m21\n"
	terms, err := LocalTerms(answer(mac))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Term{"your Flipper's name", "T3stn4m2"}); !slices.Contains(terms, want) {
		t.Errorf("got %q, want it to contain %q", terms, want)
	}
}

func TestOwnTermsReadsThePrivateList(t *testing.T) {
	got := OwnTerms("# people and places\n\n  Testville  \nAunt Example\r\n")
	want := []Term{{"a word from your private list", "Testville"}, {"a word from your private list", "Aunt Example"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
