package gate

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Run runs a command and returns what it printed.
type Run func(name string, args ...string) (string, error)

// RunCommand returns what runs commands on this Mac, until ctx ends.
func RunCommand(ctx context.Context) Run {
	return func(name string, args ...string) (string, error) {
		return command(ctx, "", nil, nil, name, args...)
	}
}

// What to ask this Mac, and how to find the private part in its answer.
var questions = []struct {
	what     string
	command  string
	find     *regexp.Regexp
	common   *regexp.Regexp // answers that many Macs give, if there are any
	everyMac bool           // no answer means that something is wrong
}{
	{"your login name", "id -un", regexp.MustCompile(`(.+)`), nil, true},
	{"your full name", "id -F", regexp.MustCompile(`(.+)`), nil, false},
	{"this Mac's name", "scutil --get ComputerName", regexp.MustCompile(`(.+)`), productName, true},
	{"this Mac's name", "scutil --get LocalHostName", regexp.MustCompile(`(.+)`), productName, true},
	{"this Mac's serial number", "ioreg -rd1 -c IOPlatformExpertDevice", regexp.MustCompile(`"IOPlatformSerialNumber" = "([^"]+)"`), nil, true},
	{"this Mac's hardware ID", "ioreg -rd1 -c IOPlatformExpertDevice", regexp.MustCompile(`"IOPlatformUUID" = "([^"]+)"`), nil, true},
	{"a hardware address of this Mac", "ifconfig -a", regexp.MustCompile(`\bether (\S+)`), nil, true},
	// Only addresses that can be reached from other computers. Version 4
	// addresses are recognised by their form.
	{"a network address of this Mac", "ifconfig -a", regexp.MustCompile(`\binet6 ((?:[23]|f[cd])\S+)`), nil, false},
	{"this Mac's time zone", "readlink /etc/localtime", regexp.MustCompile(`zoneinfo/(\w+/.+)`), nil, false},
	{"this Mac's model or processor", "sysctl -n hw.model machdep.cpu.brand_string", regexp.MustCompile(`(.+)`), nil, true},
	{"your Git signing key", gitSetting + "user.signingkey", regexp.MustCompile(`(.+)`), nil, false},
	// Listing the folder does not open the port.
	{"your Flipper's name", "ls /dev", regexp.MustCompile(`(?m)^cu\.usbmodemflip_(.+)\d$`), nil, false},
	{"a device of this Mac", "ls /dev", regexp.MustCompile(`(?m)^cu\.(.+)$`),
		regexp.MustCompile(`^(?:Bluetooth-Incoming-Port|debug-console|wlan-debug|usbmodem(?:\d*|flip_.+))$`), false},
}

// productName is what Apple calls a Mac, perhaps with a number after it.
var productName = regexp.MustCompile(`^(?i:Mac|MacBook|iMac|Pro|Air|mini|Studio|[^\pL])+$`)

// The two spaces pass an empty default, so a missing setting is not an error.
const gitSetting = "git config --global --default  --get "

// LocalTerms asks this Mac for the names and numbers that identify it and its
// user. It fails if it cannot find out, because then nothing can be ruled out.
func LocalTerms(run Run) ([]Term, error) {
	var terms []Term
	for _, q := range questions {
		out, err := ask(run, q.command)
		if err != nil {
			return nil, err
		}
		answers := q.find.FindAllStringSubmatch(out, -1)
		if answers == nil && q.everyMac {
			return nil, fmt.Errorf("gate: %s did not give %s", q.command, q.what)
		}
		for _, a := range answers {
			if q.common == nil || !q.common.MatchString(a[1]) {
				terms = append(terms, Term{q.what, a[1]})
			}
		}
	}
	name, err := ask(run, gitSetting+"user.name")
	if err != nil {
		return nil, err
	}
	email, err := ask(run, gitSetting+"user.email")
	if err != nil {
		return nil, err
	}
	terms = append(terms, gitTerms(strings.TrimSpace(name), strings.TrimSpace(email))...)
	return slices.DeleteFunc(terms, func(t Term) bool {
		// One letter or a short number identifies nobody and is everywhere.
		n := length(t.Text)
		return n < 2 || n < 5 && !strings.ContainsFunc(t.Text, unicode.IsLetter)
	}), nil
}

// length returns how many letters and digits a text has.
func length(text string) int {
	_, joined := split([]byte(text))
	return utf8.RuneCountInString(joined)
}

func ask(run Run, command string) (string, error) {
	words := strings.Split(command, " ")
	out, err := run(words[0], words[1:]...)
	if err != nil {
		return "", fmt.Errorf("gate: %s: %w", command, err)
	}
	return out, nil
}

// gitTerms returns the private parts of the user's Git identity. A GitHub user
// name and no-reply address are public.
func gitTerms(name, email string) []Term {
	var terms []Term
	login, public := githubLogin(email)
	if name != "" && !strings.EqualFold(name, login) {
		terms = append(terms, Term{"your Git name", name})
	}
	if email != "" && !public {
		terms = append(terms, Term{"your Git email address", email})
		// Often a name. Shorter ones can be ordinary words.
		if user, _, _ := strings.Cut(email, "@"); utf8.RuneCountInString(user) >= 5 {
			terms = append(terms, Term{"part of your Git email address", user})
		}
	}
	return terms
}

// OwnTerms reads the user's private list: one word, name or number per line.
func OwnTerms(list string) ([]Term, error) {
	var terms []Term
	number := 0
	for line := range strings.Lines(list) {
		number++
		word := strings.TrimSpace(line)
		if word == "" || strings.HasPrefix(word, "#") {
			continue
		}
		if length(word) < 2 {
			return nil, fmt.Errorf("gate: line %d of your private word list is too short. Write at least two letters or digits", number)
		}
		if strings.Contains(word, "#") { // the whole line would be one term, which never turns up
			return nil, fmt.Errorf("gate: line %d of your private word list has a remark. Write it on a line of its own, after #", number)
		}
		terms = append(terms, Term{"a word from your private list", word})
	}
	return terms, nil
}
