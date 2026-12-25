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
		"readlink /etc/localtime":                              "/var/db/timezone/zoneinfo/Testland/Test_City\n",
		"sysctl -n hw.model machdep.cpu.brand_string":          "Test15,6\nTest M3 Pro\n",
		"ls /dev": "cu.Bluetooth-Incoming-Port\ncu.JanesHeadphones\ncu.debug-console\ncu.usbmodem1101\ncu.usbmodemflip_Testname1\ncu.usbserial-TEST12\ncu.wlan-debug\nnull\ntty.JanesHeadphones\n",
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
		{"this Mac's time zone", "Testland/Test_City"},
		{"this Mac's model or processor", "Test15,6"},
		{"this Mac's model or processor", "Test M3 Pro"},
		{"your Git signing key", "TEST KEY"},
		{"your Flipper's name", "Testname"},
		{"a device of this Mac", "JanesHeadphones"},
		{"a device of this Mac", "usbserial-TEST12"},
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
		{"an address whose first part has five letters", "Jane Q. Doe", "janeq@example.com",
			[]Term{{"your Git name", "Jane Q. Doe"}, {"your Git email address", "janeq@example.com"}, {"part of your Git email address", "janeq"}}},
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
	mac["readlink /etc/localtime"] = "/var/db/timezone/zoneinfo/UTC\n"
	for _, key := range []string{"name", "email", "signingkey"} {
		mac["git config --global --default  --get user."+key] = "\n"
	}
	got, err := LocalTerms(answer(mac))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 9 {
		t.Errorf("got %d terms %q, want the 9 that every Mac has", len(got), got)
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
	for _, command := range []string{"id -un", "scutil --get ComputerName", "scutil --get LocalHostName", "ioreg -rd1 -c IOPlatformExpertDevice", "ifconfig -a", "sysctl -n hw.model machdep.cpu.brand_string"} {
		mac := testMac()
		mac[command] = "something unexpected\n"
		if !strings.HasPrefix(command, "ioreg") && !strings.HasPrefix(command, "ifconfig") {
			mac[command] = "\n"
		}
		if _, err := LocalTerms(answer(mac)); err == nil || !strings.Contains(err.Error(), command) {
			t.Errorf("%s says nothing useful: got error %v, want one that names the command", command, err)
		}
	}
}

func TestLocalTermsWorksOnThisMac(t *testing.T) {
	terms, err := LocalTerms(RunCommand(t.Context()))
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

func TestLocalTermsSkipsNamesThatEveryMacCanHave(t *testing.T) {
	for _, name := range []string{"Mac", "MacBook Pro", "MacBook-Pro-2", "macbook-air", "iMac", "Mac mini (3)", "Mac Studio"} {
		mac := testMac()
		mac["scutil --get ComputerName"], mac["scutil --get LocalHostName"] = name+"\n", name+"\n"
		terms, err := LocalTerms(answer(mac))
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(terms, func(t Term) bool { return t.What == "this Mac's name" }) {
			t.Errorf("%q counts as private", name)
		}
	}
}

// In some languages macOS names a Mac after its product, then its owner.
func TestLocalTermsKeepsNamesThatHoldAPersonsName(t *testing.T) {
	for _, name := range []string{"MacBook Pro von Jane", "Janes MacBook Pro", "Mac de Jane"} {
		mac := testMac()
		mac["scutil --get ComputerName"] = name + "\n"
		terms, err := LocalTerms(answer(mac))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(terms, Term{"this Mac's name", name}) {
			t.Errorf("%q counts as a name that every Mac can have", name)
		}
	}
}

// What is so short says little about its user, and is everywhere.
func TestLocalTermsSkipsWhatIsTooShort(t *testing.T) {
	mac := testMac()
	mac["id -un"], mac["id -F"], mac[gitSetting+"user.signingkey"] = "j\n", "1234\n", "--\n"
	mac["sysctl -n hw.model machdep.cpu.brand_string"] = "12345\nTest M3 Pro\n"
	terms, err := LocalTerms(answer(mac))
	if err != nil {
		t.Fatal(err)
	}
	for _, short := range []string{"j", "--", "1234"} {
		if slices.ContainsFunc(terms, func(t Term) bool { return t.Text == short }) {
			t.Errorf("%q counts as private", short)
		}
	}
	if !slices.Contains(terms, Term{"this Mac's model or processor", "12345"}) {
		t.Error("a number of five digits does not count as private")
	}
}

// Addresses that begin with fc or fd stay in a home network, but say which one.
// Devices whose names macOS takes from a serial number say whose they are.
func TestLocalTermsFindsAddressesAndDevicesOfAHomeNetwork(t *testing.T) {
	mac := testMac()
	mac["ifconfig -a"] += "\tinet6 fd12:3456:" + ":17 prefixlen 64\n"
	mac["ls /dev"] += "cu.usbmodemTEST7\n"
	terms, err := LocalTerms(answer(mac))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []Term{{"a network address of this Mac", "fd12:3456:" + ":17"}, {"a device of this Mac", "usbmodemTEST7"}} {
		if !slices.Contains(terms, want) {
			t.Errorf("got %q, want it to contain %q", terms, want)
		}
	}
}

func TestOwnTermsReadsThePrivateList(t *testing.T) {
	got, err := OwnTerms("# people and places\n\n  Testville  \n  # family\nAunt Example\r\n42\n")
	want := []Term{{"a word from your private list", "Testville"}, {"a word from your private list", "Aunt Example"}, {"a word from your private list", "42"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q and %v, want %q", got, err, want)
	}
}

func TestOwnTermsRefusesWhatCannotBeSearchedFor(t *testing.T) {
	const short, remark = "line 3 of your private word list is too short", "line 3 of your private word list has a remark"
	for entry, want := range map[string]string{"x": short, "7": short, "-": short, "é": short, "Testname   # my Flipper": remark, "Testville# home": remark} {
		if _, err := OwnTerms("Testville\n\n" + entry + "\n"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got error %v, want one that says %q", entry, err, want)
		}
	}
}
