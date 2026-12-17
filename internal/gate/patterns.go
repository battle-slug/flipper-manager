package gate

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// pattern describes private data that looks the same on every computer.
type pattern struct {
	what   string
	find   *regexp.Regexp
	madeUp func(match string) bool // whether a match is harmless, such as an example
}

var patterns = []pattern{
	{
		"a home folder path",
		// Before /home/, anything that can belong to a longer path or web address is left out.
		regexp.MustCompile(`(?:/Users/|(?:^|[^\pL\pN_.~}-])/home/|\\Users\\)[\pL\pN_](?:[\pL\pN._-]*[\pL\pN_])?`),
		oneOf(`.*[/\\](?:you|Shared)`),
	},
	{
		"an email address",
		regexp.MustCompile(`[\pL\pN._%+-]+@(?:[\pL\pN-]+\.)+\pL{2,}`),
		oneOf(`noreply@anthropic\.com`, `.+@users\.noreply\.github\.com`, `git@github\.com`, `.+[@.]example\.(?:com|net|org)`, `.+\.(?:example|invalid|test)`,
			`.+@\dx\.(?:png|jpe?g|gif|webp|avif|svg)`), // a picture for sharp screens
	},
	{
		"a hardware address or card ID",
		// The second form is how arp prints one. The third is how a Flipper prints a card.
		regexp.MustCompile(`(?i)\b[0-9a-f]{2}(?:-[0-9a-f]{2}){5,}\b|(?:^|[^0-9a-z:])[0-9a-f]{1,2}(?::[0-9a-f]{1,2}){5,}\b|\bUID: *[0-9a-f]{2}(?:[ :-]?[0-9a-f]{2}){3,}\b`),
		oneOf(`(?i:UID:|[^0-9a-z])?[0 :-]+`, `(?i).?00:00:5e:00:53:[0-9a-f]{2}`, `.?[0-9a-f](?::[0-9a-f])+`), // the last is a ratio
	},
	{
		"a network address",
		regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3,}\b`),
		exampleAddress,
	},
	{
		"a network address",
		// The whole run of characters, so that a::before in a style sheet is no address.
		regexp.MustCompile(`[\pL\pN_-]*(?::[\pL\pN_-]*){2,}`),
		exampleRun,
	},
	{
		"a computer name",
		regexp.MustCompile(`(?:^|[^\pL\pN.-])(?:[\pL\pN-]+\.(?:local|LOCAL|lan|home\.arpa|fritz\.box)|(?:[\pL\pN-]+\.)+ts\.net)\b(?:\.\w+)?`),
		oneOf(`.*\.(?:local|LOCAL|lan|arpa|box|net)\.\w+`), // such as settings.local.json
	},
	{
		"a temporary folder path",
		regexp.MustCompile(`/var/folders/\w|/private/(?:tmp|var)/\w`),
		oneOf(),
	},
	{
		"an embedded file, which can hide private data",
		regexp.MustCompile(`data:[\w.+/;=-]*;base64,[\w+/%-]{8,}`),
		oneOf(),
	},
	{
		"a local time, which shows your time zone",
		// Offsets go up to 14 hours. One with seconds is the end of a range of times.
		regexp.MustCompile(`\d{2}:\d{2}:\d{2}(?:[.,]\d+)?(?: \d{4})? ?(?:GMT|UTC)?[+-](?:0\d|1[0-4]):?\d{2}(?::\d{2})?\b`),
		oneOf(`.*[+-]00:?00`, `15:04:05.*`, `.*[+-]\d{2}:\d{2}:\d{2}`), // the second is how Go describes a format
	},
	{
		"a Flipper's name",
		// After hardware_name: the console, JSON or YAML, which source code with a
		// small letter after the colon is not, and the binary protocol.
		regexp.MustCompile(`usbmodemflip_[\pL\pN]+|\bflip_\p{Lu}[\pL\pN]+|hardware[._]name(?: +: *|"?: *["']|: \p{Lu}|\x12[\x01-\x1f])[\pL\pN]+`),
		oneOf(`.*Testname[\pL\pN]*`),
	},
	{
		"a Flipper's hardware ID or Bluetooth address",
		regexp.MustCompile(`(?i)hardware[._]uid[^0-9a-z]{1,40}[0-9a-f]{16}|ble[._]mac[^0-9a-z]{1,40}[0-9a-f]{12}`),
		oneOf(`.*[^0-9A-Za-z]0+`),
	},
	{
		"a card, key or remote saved on a Flipper",
		regexp.MustCompile(`Filetype: Flipper (?:NFC|RFID|iButton|SubGhz|U2F)\b`),
		oneOf(),
	},
	{
		// GitHub writes such lines into messages when it combines changes.
		realName,
		regexp.MustCompile(`(?im)^[ \t]*[a-z-]+-by:.*@users\.noreply\.github\.com>`),
		func(match string) bool {
			_, person, _ := strings.Cut(match, ":")
			name, address, _ := strings.Cut(person, "<")
			login, _ := githubLogin(strings.TrimSuffix(address, ">"))
			return strings.EqualFold(strings.TrimSpace(name), login)
		},
	},
}

// oneOf returns a check for a match that is exactly one of these expressions.
func oneOf(expressions ...string) func(string) bool {
	if len(expressions) == 0 {
		return func(string) bool { return false }
	}
	return regexp.MustCompile(`^(?s:` + strings.Join(expressions, "|") + `)$`).MatchString
}

// Addresses that say nothing about a network: those of every computer, those
// reserved for documentation, netmasks, and the first ones of private ranges.
var exampleRanges = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/32"),
	netip.MustParsePrefix("192.168.0.0/32"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("255.0.0.0/8"),
	netip.MustParsePrefix("::/3"), // no network uses these
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("fc00::/128"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

// exampleRun checks the address in a run of characters and colons, which a
// label, a port or a colon can touch.
func exampleRun(run string) bool {
	_, later, _ := strings.Cut(run, ":")
	earlier := run[:strings.LastIndex(run, ":")]
	for _, text := range []string{run, later, earlier} {
		if _, err := netip.ParseAddr(text); err == nil {
			return exampleAddress(text)
		}
	}
	return true
}

// exampleAddress also accepts text that only resembles an address, such as a
// version number with five parts or that of a browser, 143.0.0.0.
func exampleAddress(match string) bool {
	address, err := netip.ParseAddr(match)
	if err != nil || strings.HasSuffix(match, ".0.0.0") {
		return true
	}
	// Some computers put their hardware address in here, split by ff:fe.
	if b := address.As16(); address.IsLinkLocalUnicast() && b[11] == 0xff && b[12] == 0xfe {
		return false
	}
	return slices.ContainsFunc(exampleRanges, func(r netip.Prefix) bool { return r.Contains(address) })
}
