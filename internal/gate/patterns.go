package gate

import (
	"net/netip"
	"regexp"
	"strings"
)

// pattern describes private data that looks the same on every computer.
type pattern struct {
	what   string
	find   *regexp.Regexp
	madeUp func(match string) bool // whether a match is only an example
}

var patterns = []pattern{
	{
		"a home folder path",
		regexp.MustCompile(`(?m)(?:/Users/|(?:^|[\s"'=(:])/home/|\\Users\\)[\pL\pN_][\pL\pN._-]*`),
		oneOf(`/Users/(?:you|Shared)`),
	},
	{
		"an email address",
		regexp.MustCompile(`[\pL\pN._%+-]+@(?:[\pL\pN-]+\.)+\pL{2,}`),
		oneOf(`noreply@anthropic\.com`, `.+@users\.noreply\.github\.com`, `git@github\.com`, `.+[@.]example\.(?:com|net|org)`, `.+\.(?:example|invalid|test)`),
	},
	{
		"a hardware address or card ID",
		regexp.MustCompile(`(?i)\b[0-9a-f]{2}(?:[:-][0-9a-f]{2}){5,}\b`),
		oneOf(`(?:00[:-])+00`, `(?i)00:00:5e:00:53:[0-9a-f]{2}`),
	},
	{
		"a network address",
		regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3,}\b`),
		exampleAddress,
	},
	{
		"a computer name",
		regexp.MustCompile(`(?im)(?:^|[^\pL\pN.-])[\pL\pN-]+\.local\b(?:\.\w+)?`),
		func(match string) bool { return !strings.HasSuffix(strings.ToLower(match), ".local") },
	},
	{
		"a temporary folder path",
		regexp.MustCompile(`/var/folders/\w|/private/(?:tmp|var)/\w`),
		oneOf(),
	},
	{
		"a Flipper's name",
		regexp.MustCompile(`usbmodemflip_[\pL\pN]+`),
		oneOf(`usbmodemflip_Testname\d*`),
	},
}

// oneOf returns a check for a match that is exactly one of these expressions.
func oneOf(expressions ...string) func(string) bool {
	if len(expressions) == 0 {
		return func(string) bool { return false }
	}
	return regexp.MustCompile(`^(?:` + strings.Join(expressions, "|") + `)$`).MatchString
}

// Addresses of this computer itself, and those reserved for documentation.
var exampleRanges = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("0.0.0.0/32"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
}

// exampleAddress also accepts text that only resembles an address, such as a
// version number with five parts.
func exampleAddress(match string) bool {
	address, err := netip.ParseAddr(match)
	if err != nil {
		return true
	}
	for _, r := range exampleRanges {
		if r.Contains(address) {
			return true
		}
	}
	return false
}
