package gate

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Run runs a command and returns what it printed.
type Run func(name string, args ...string) (string, error)

// RunCommand runs a command on this Mac.
func RunCommand(name string, args ...string) (string, error) { return command("", nil, name, args...) }

// What to ask this Mac, and how to find the private part in its answer.
var questions = []struct {
	what     string
	command  string
	find     *regexp.Regexp
	everyMac bool // no answer means that something is wrong
}{
	{"your login name", "id -un", regexp.MustCompile(`(.+)`), true},
	{"your full name", "id -F", regexp.MustCompile(`(.+)`), false},
	{"this Mac's name", "scutil --get ComputerName", regexp.MustCompile(`(.+)`), true},
	{"this Mac's name", "scutil --get LocalHostName", regexp.MustCompile(`(.+)`), true},
	{"this Mac's serial number", "ioreg -rd1 -c IOPlatformExpertDevice", regexp.MustCompile(`"IOPlatformSerialNumber" = "([^"]+)"`), true},
	{"this Mac's hardware ID", "ioreg -rd1 -c IOPlatformExpertDevice", regexp.MustCompile(`"IOPlatformUUID" = "([^"]+)"`), true},
	{"a hardware address of this Mac", "ifconfig -a", regexp.MustCompile(`\bether (\S+)`), true},
	// Only addresses that can be reached from other computers. Version 4
	// addresses are recognised by their form.
	{"a network address of this Mac", "ifconfig -a", regexp.MustCompile(`\binet6 ((?:[23]|f[cd])\S+)`), false},
	{"your Git signing key", gitSetting + "user.signingkey", regexp.MustCompile(`(.+)`), false},
	// Listing the folder does not open the port.
	{"your Flipper's name", "ls /dev", regexp.MustCompile(`(?m)^cu\.usbmodemflip_(.+)\d$`), false},
}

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
			terms = append(terms, Term{q.what, a[1]})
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
	return append(terms, gitTerms(strings.TrimSpace(name), strings.TrimSpace(email))...), nil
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

// OwnTerms reads the user's private list: one word or name per line.
func OwnTerms(list string) []Term {
	var terms []Term
	for line := range strings.Lines(list) {
		if word := strings.TrimSpace(line); word != "" && !strings.HasPrefix(word, "#") {
			terms = append(terms, Term{"a word from your private list", word})
		}
	}
	return terms
}
