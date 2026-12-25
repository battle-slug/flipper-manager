package gate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// appName is what an appid looks like. An app's folder is named after it.
var appName = regexp.MustCompile(`^[a-z0-9_]+$`)

// apps returns the folders of the Flipper apps in a Git tree, by name. It refuses
// a tree with an app that the checks would miss, or would see differently than
// Git has it. It goes by the names in Git: a Mac's disk keeps only one of two
// that differ only in case, so the copy that the checks run on loses the other.
func (g gate) apps(tree string) ([]string, error) {
	list, err := g.git(nil, "ls-tree", "-r", "-t", "-z", tree)
	if err != nil {
		return nil, err
	}
	var apps []string
	seen := map[string]string{} // what flipper-apps holds, by its path in small letters
	for entry := range strings.SplitSeq(list, "\x00") {
		about, file, _ := strings.Cut(entry, "\t")
		mode, _, _ := strings.Cut(about, " ")
		top, _, _ := strings.Cut(file, "/")
		folder, name, depth := path.Dir(file), path.Base(file), strings.Count(file, "/")
		twin := seen[strings.ToLower(file)]
		var problem string
		switch {
		case strings.EqualFold(top, "flipper-app"):
			problem = "flipper-app is no longer checked. Every app has a folder of its own, such as flipper-apps/sd_card_reader"
		case strings.EqualFold(name, "application.fam") && (top != "flipper-apps" || depth != 2):
			problem = file + " is outside flipper-apps/<appid>, where the checks look for apps. Move the app's folder there"
		case !strings.EqualFold(top, "flipper-apps"):
			continue
		case top != "flipper-apps":
			problem = top + " must be spelled flipper-apps"
		case mode == "120000":
			problem = file + " is a symlink, so the commit does not hold its content. Put the files themselves there"
		case mode == "160000":
			problem = file + " is a submodule, so the commit does not hold its content. Put the files themselves there"
		case depth == 1 && mode == "040000" && appName.MatchString(name):
			apps = append(apps, file)
		case depth == 1 && (mode == "040000" || name != "README.md"):
			problem = file + " does not belong there. flipper-apps holds a folder for each app, named after its appid in a-z, 0-9 and _, and beside them only README.md"
		case depth == 2 && strings.EqualFold(name, "application.fam") && name != "application.fam":
			problem = folder + " has an " + name + ", which must be spelled application.fam"
		case depth == 2 && (strings.EqualFold(name, "GNUmakefile") || strings.EqualFold(name, "makefile") && name != "Makefile"):
			problem = folder + " has a " + name + ", which make may read instead of its Makefile"
		case twin != "":
			problem = twin + " and " + file + " differ only in case, and a Mac's disk keeps only one of them"
		}
		if problem != "" {
			return nil, errors.New("gate: " + problem)
		}
		seen[strings.ToLower(file)] = file
	}
	for _, app := range apps {
		// Other spellings of the two names were refused above.
		if seen[app+"/application.fam"] == "" {
			return nil, errors.New("gate: " + app + " has no application.fam, so its name can't be checked")
		}
		if seen[app+"/makefile"] == "" {
			return nil, errors.New("gate: " + app + " has no Makefile, so its tests can't run")
		}
		text, err := g.git(nil, "cat-file", "blob", tree+":"+app+"/application.fam")
		if err != nil {
			return nil, err
		}
		settings, err := ReadSettings(text)
		if err != nil {
			return nil, fmt.Errorf("gate: %s/application.fam: %w", app, err)
		}
		if appid := settings["appid"]; appid != path.Base(app) {
			return nil, fmt.Errorf("gate: %s/application.fam has the appid %q, but an app's folder is named after its appid", app, appid)
		}
	}
	return apps, nil
}

// setting is a line of an application.fam that sets something: to a text, a list
// of texts, numbers in brackets, a number, a product or a type of app.
var setting = regexp.MustCompile(`^    ([a-z_]+)=("[^"\\]*"|\["[^"\\]*"(?:, "[^"\\]*")*\]|\(\d+(?:, \d+)*\)|\d+(?: \* \d+)*|FlipperAppType\.[A-Z]+),$`)

// ReadSettings returns what an application.fam sets, texts without their quotes.
// ufbt runs that file as a Python program, which could work out anything. So
// each line has one of a few plain forms, and any other line is refused.
func ReadSettings(text string) (map[string]string, error) {
	settings := map[string]string{}
	brackets := 0 // those of App(...) that were read
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		found := setting.FindStringSubmatch(line)
		switch {
		case line == "" || strings.HasPrefix(strings.TrimLeft(line, " "), "#"):
		case line == "App(" && brackets == 0, line == ")" && brackets == 1:
			brackets++
		case found != nil && brackets == 1:
			if _, twice := settings[found[1]]; twice {
				return nil, fmt.Errorf("line %d sets %s again", i+1, found[1])
			}
			settings[found[1]] = strings.Trim(found[2], `"`)
		default:
			return nil, fmt.Errorf("cannot read line %d: %q", i+1, line)
		}
	}
	if brackets != 2 {
		return nil, errors.New("its App(...) is missing or has no end")
	}
	return settings, nil
}

// checkApps runs the tests of each app, which also measure their coverage. They
// use every core, so the apps take turns. How long each took goes to out.
func checkApps(ctx context.Context, tree string, apps []string, out io.Writer) error {
	// make gets only what it needs: where programs and temporary files are, the
	// home folder that Homebrew needs, Xcode's folder and the language. The
	// developer's other settings would change what the checks do: MAKEFLAGS=n
	// runs nothing, LSAN_OPTIONS can let AddressSanitizer go on after a report,
	// and CCC_OVERRIDE_OPTIONS changes every call of clang.
	env := slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return !slices.Contains([]string{"PATH", "HOME", "TMPDIR", "DEVELOPER_DIR", "LANG"}, name) && !strings.HasPrefix(name, "LC_")
	})
	for _, app := range apps {
		begin := time.Now()
		printed, err := command(ctx, filepath.Join(tree, app), env, nil, "make", "check")
		fmt.Fprintf(out, "make -C %s check took %v\n", app, time.Since(begin).Round(time.Second))
		if err != nil {
			return fmt.Errorf("The tests of %s or their coverage fail. Run them with: make -C %[1]s check\n%w%s", app, err, printed)
		}
	}
	return nil
}
