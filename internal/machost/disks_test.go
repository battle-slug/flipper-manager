package machost

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"flippermanager/internal/usb"
)

// diskutil is a made-up answer of diskutil, from testdata/diskutil.
func diskutil(t *testing.T, name string) answer {
	t.Helper()
	text, err := os.ReadFile("../../testdata/diskutil/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return answer{stdout: string(text)}
}

// listDisks lists the external physical disks, the only ones that the SD Card
// Reader's disk can be.
const listDisks = "/usr/sbin/diskutil list -plist external physical"

// infoDisk4 asks about the whole disk that the made-up lists show first.
const infoDisk4 = "/usr/sbin/diskutil info -plist disk4"

// lentCard is the made-up card of list-reader.plist.
var lentCard = usb.Card{Disk: "disk4", Volume: "Flipper_SD", MountPoint: "/Volumes/Flipper_SD"}

func TestLentCardWithoutExternalDisks(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{listDisks: diskutil(t, "list-none.plist")})
	if card, err := mac.LentCard(t.Context()); card != nil || err != nil {
		t.Errorf("LentCard = %+v, %v, want no card", card, err)
	}
}

// changed is a made-up answer with every from replaced by to.
func changed(a answer, from, to string) answer {
	a.stdout = strings.ReplaceAll(a.stdout, from, to)
	return a
}

// named is info-reader.plist with these keys set to these strings.
func named(t *testing.T, keysAndValues ...string) answer {
	t.Helper()
	info := diskutil(t, "info-reader.plist")
	for i := 0; i < len(keysAndValues); i += 2 {
		key := "<key>" + keysAndValues[i] + "</key>\n\t<string>"
		start := strings.Index(info.stdout, key)
		if start < 0 {
			t.Fatalf("info-reader.plist has no string %s", keysAndValues[i])
		}
		start += len(key)
		end := start + strings.Index(info.stdout[start:], "</string>")
		info.stdout = info.stdout[:start] + keysAndValues[i+1] + info.stdout[end:]
	}
	return info
}

// infoDisk5 asks about the second whole disk of list-two.plist.
const infoDisk5 = "/usr/sbin/diskutil info -plist disk5"

// In list-two.plist disk4 is a USB stick and disk5 the lent card.
func TestLentCardLeavesOtherDisksAlone(t *testing.T) {
	stick := changed(diskutil(t, "info-reader.plist"), "Flipper SD Card Reader", "Generic Flash Disk")
	mac := macWithPrograms(t, map[string]answer{
		listDisks: diskutil(t, "list-two.plist"),
		infoDisk4: stick,
		infoDisk5: changed(diskutil(t, "info-reader.plist"), "disk4", "disk5"),
	})
	want := usb.Card{Disk: "disk5", Volume: "Flipper_SD", MountPoint: "/Volumes/Flipper_SD"}
	if card, err := mac.LentCard(t.Context()); err != nil || card == nil || *card != want {
		t.Errorf("LentCard = %+v, %v, want %+v", card, err, want)
	}
}

// Two Flippers could lend their cards at once. Ejecting one of them would surprise.
func TestLentCardRefusesTwoReaders(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{
		listDisks: diskutil(t, "list-two.plist"),
		infoDisk4: diskutil(t, "info-reader.plist"),
		infoDisk5: changed(diskutil(t, "info-reader.plist"), "disk4", "disk5"),
	})
	if card, err := mac.LentCard(t.Context()); card != nil || err == nil || !strings.HasPrefix(err.Error(), "machost: ") {
		t.Errorf("LentCard = %+v, %v, want only a machost error", card, err)
	}
}

// macOS names a USB disk after the INQUIRY strings of its device, here vendor
// "Flipper" and product "SD Card Reader". Which of the forms below it shows, and
// in which key, is measured on the device (U6). Apple's own card reader has the
// same product name, so the vendor must be there.
func TestLentCardMatchesOnlyTheReadersName(t *testing.T) {
	for _, test := range []struct {
		media, registry string
		reader          bool
	}{
		{"Flipper SD Card Reader", "Flipper SD Card Reader Media", true},
		{"Flipper SD Card Reader Media", "Flipper SD Card Reader Media", true},
		{"Flipper SD Card Reader", "", true},
		{"SD Card Reader", "Flipper SD Card Reader Media", true},
		{"SD Card Reader", "Flipper SD Card Reader", true},
		{"SD Card Reader", "SD Card Reader Media", false},
		{"APPLE SD Card Reader Media", "APPLE SD Card Reader Media", false},
		{"Built In SDXC Reader", "Built In SDXC Reader Media", false},
		{"flipper sd card reader", "flipper sd card reader media", false},
		{" Flipper SD Card Reader", "Flipper SD Card Reader Media ", false},
		{"Flipper SD Card Reader 2", "Flipper SD Card Reader 2 Media", false},
		{"Flipper", "Flipper Media", false},
		{"", "", false},
	} {
		info := named(t, "MediaName", test.media, "IORegistryEntryName", test.registry)
		mac := macWithPrograms(t, map[string]answer{listDisks: diskutil(t, "list-reader.plist"), infoDisk4: info})
		card, err := mac.LentCard(t.Context())
		if err != nil || (card != nil) != test.reader {
			t.Errorf("media name %q and registry name %q: LentCard = %+v, %v, want a card: %v", test.media, test.registry, card, err, test.reader)
		}
	}
}

// The card's volume can start at its first block, with no partition table.
// Then the whole disk has the volume.
func TestLentCardWithoutPartitionTable(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{listDisks: diskutil(t, "list-whole.plist"), infoDisk4: diskutil(t, "info-reader.plist")})
	if card, err := mac.LentCard(t.Context()); err != nil || card == nil || *card != lentCard {
		t.Errorf("LentCard = %+v, %v, want %+v", card, err, lentCard)
	}
}

// Finder shows only mounted volumes. A partition that isn't mounted still has a
// name in the list.
func TestLentCardTakesTheMountedVolume(t *testing.T) {
	for list, want := range map[string]usb.Card{
		"list-partitions.plist": lentCard,
		"list-unmounted.plist":  {Disk: "disk4"},
	} {
		mac := macWithPrograms(t, map[string]answer{listDisks: diskutil(t, list), infoDisk4: diskutil(t, "info-reader.plist")})
		if card, err := mac.LentCard(t.Context()); err != nil || card == nil || *card != want {
			t.Errorf("%s: LentCard = %+v, %v, want %+v", list, card, err, want)
		}
	}
}

// The volume's name comes from the card. Finder shows it as it is.
func TestLentCardWithAnOddName(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{listDisks: diskutil(t, "list-odd-name.plist"), infoDisk4: diskutil(t, "info-reader.plist")})
	want := usb.Card{Disk: "disk4", Volume: "Kärtchen & <Zwei> 🦊", MountPoint: "/Volumes/Kärtchen & <Zwei> 🦊"}
	if card, err := mac.LentCard(t.Context()); err != nil || card == nil || *card != want {
		t.Errorf("LentCard = %+v, %v, want %+v", card, err, want)
	}
}

// open starts an app when given one, and takes some arguments for web addresses.
// A card can have any name, such as one that ends in .app, and Finder opens such
// a folder as the app. Then the page offers no Open in Finder, but names the card.
func TestLentCardOnlyOpensPlainFolders(t *testing.T) {
	for _, mountPoint := range []string{
		"/Volumes/Evil.app",
		"/Volumes/.hidden",
		"/Volumes/..",
		"/Volumes/",
		"/Volumes/Flipper_SD/inner",
		"/Volumes//Flipper_SD",
		"/opt/Flipper_SD",
		"Volumes/Flipper_SD",
		"/Volumes",
	} {
		list := changed(diskutil(t, "list-reader.plist"), "<string>/Volumes/Flipper_SD</string>", "<string>"+mountPoint+"</string>")
		mac := macWithPrograms(t, map[string]answer{listDisks: list, infoDisk4: diskutil(t, "info-reader.plist")})
		want := usb.Card{Disk: "disk4", Volume: "Flipper_SD"}
		if card, err := mac.LentCard(t.Context()); err != nil || card == nil || *card != want {
			t.Errorf("mounted at %q: LentCard = %+v, %v, want %+v", mountPoint, card, err, want)
		}
	}
}

// mustFailPlainly checks that an error comes from machost and says nothing that
// the made-up answers say about the disks: names, mount points, identifiers.
func mustFailPlainly(t *testing.T, what string, card *usb.Card, err error) {
	t.Helper()
	if card != nil || err == nil || !strings.HasPrefix(err.Error(), "machost: ") {
		t.Errorf("%s: got %+v, %v, want only a machost error", what, card, err)
		return
	}
	for _, private := range []string{"Flipper_SD", "Volumes", "STICK", "disk4", "disk5", "Reader", "Zwei"} {
		if strings.Contains(err.Error(), private) {
			t.Errorf("%s: the error %q tells %q", what, err, private)
		}
	}
}

// When the answers make no sense, the page offers neither Open in Finder nor
// Eject, and doesn't say that the card has gone.
func TestLentCardRefusesStrangeLists(t *testing.T) {
	list := diskutil(t, "list-reader.plist").stdout
	entry := func(from, to string) string { return strings.Replace(list, from, to, 1) }
	const partitionID = "<key>DeviceIdentifier</key>\n\t\t\t\t\t<string>disk4s1</string>"
	for name, answer := range map[string]string{
		"not XML":                          "AllDisksAndPartitions: disk4\n",
		"cut off":                          list[:len(list)/2],
		"no value":                         `<plist version="1.0"></plist>`,
		"two values":                       `<plist version="1.0"><dict/><dict/></plist>`,
		"not a property list":              `<html><dict/></html>`,
		"an array at the top":              `<plist version="1.0"><array/></plist>`,
		"no key":                           `<plist version="1.0"><dict><string>x</string><array/></dict></plist>`,
		"a key without a value":            `<plist version="1.0"><dict><key>AllDisksAndPartitions</key></dict></plist>`,
		"disks as a string":                `<plist version="1.0"><dict><key>AllDisksAndPartitions</key><string>disk4</string></dict></plist>`,
		"a disk as a string":               `<plist version="1.0"><dict><key>AllDisksAndPartitions</key><array><string>disk4</string></array></dict></plist>`,
		"a disk without an identifier":     entry("<key>DeviceIdentifier</key>\n\t\t\t<string>disk4</string>", ""),
		"an identifier as a number":        entry("<string>disk4</string>\n\t\t\t<key>OSInternal</key>", "<integer>4</integer>\n\t\t\t<key>OSInternal</key>"),
		"an identifier with more in it":    entry("<string>disk4</string>\n\t\t\t<key>OSInternal</key>", "<string>disk4<string>x</string></string>\n\t\t\t<key>OSInternal</key>"),
		"an option as identifier":          strings.ReplaceAll(list, ">disk4<", ">-disk4<"),
		"a command as identifier":          strings.ReplaceAll(list, ">disk4<", ">disk4; eject<"),
		"a partition as whole disk":        strings.ReplaceAll(list, ">disk4<", ">disk4s2<"),
		"a raw disk":                       strings.ReplaceAll(list, ">disk4<", ">rdisk4<"),
		"a leading zero":                   strings.ReplaceAll(list, ">disk4<", ">disk04<"),
		"too many digits":                  strings.ReplaceAll(list, ">disk4<", ">disk12345<"),
		"a line break":                     strings.ReplaceAll(list, ">disk4<", ">disk4\n<"),
		"partitions as a string":           entry("<array>\n\t\t\t\t<dict>", "<string/><array>\n\t\t\t\t<dict>"),
		"a partition as a string":          entry("<array>\n\t\t\t\t<dict>", "<array>\n\t\t\t\t<string>disk4s1</string><dict>"),
		"a partition of another disk":      entry(partitionID, strings.Replace(partitionID, ">disk4s1<", ">disk5s1<", 1)),
		"a partition without a number":     entry(partitionID, strings.Replace(partitionID, ">disk4s1<", ">disk4s<", 1)),
		"a partition number 0":             entry(partitionID, strings.Replace(partitionID, ">disk4s1<", ">disk4s0<", 1)),
		"a mount point as a number":        entry("<string>/Volumes/Flipper_SD</string>", "<integer>1</integer>"),
		"a volume name as a number":        entry("<string>Flipper_SD</string>\n\t\t\t\t\t<key>VolumeUUID</key>", "<integer>1</integer>\n\t\t\t\t\t<key>VolumeUUID</key>"),
		"another character set":            strings.Replace(list, `encoding="UTF-8"`, `encoding="ISO-8859-1"`, 1),
		"an unknown entity":                entry("Flipper_SD</string>", "&card;</string>"),
		"a key with more in it":            entry("<key>AllDisksAndPartitions</key>", "<key>AllDisksAndPartitions<x/></key>"),
		"a disk's dictionary out of order": entry("<key>Content</key>\n\t\t\t<string>FDisk_partition_scheme</string>", "<string>FDisk_partition_scheme</string>\n\t\t\t<key>Content</key>"),
	} {
		mac := &host{run: func(_ context.Context, program string, args ...string) (string, string, int, error) {
			if strings.Join(args, " ") == "info -plist disk4" {
				return diskutil(t, "info-reader.plist").stdout, "", 0, nil
			}
			return answer, "", 0, nil
		}}
		card, err := mac.LentCard(t.Context())
		mustFailPlainly(t, name, card, err)
	}
}

// diskutil exits with 0 when it worked, also when there is no disk.
func TestLentCardReportsFailedRuns(t *testing.T) {
	list, info := diskutil(t, "list-reader.plist"), diskutil(t, "info-reader.plist")
	failed := func(a answer, exit int, err error) answer {
		a.exit, a.err, a.stderr = exit, err, "Could not find disk: Flipper_SD on /Volumes/Flipper_SD\n"
		return a
	}
	for name, answers := range map[string]map[string]answer{
		"the list doesn't start": {listDisks: failed(answer{}, 0, errors.New("no such program"))},
		"the list fails":         {listDisks: failed(list, 1, nil)},
		"the list is killed":     {listDisks: failed(list, -1, nil)},
		"the list takes long":    {listDisks: failed(answer{}, 0, context.DeadlineExceeded)},
		"the info doesn't start": {listDisks: list, infoDisk4: failed(answer{}, 0, errors.New("no such program"))},
		"the info fails":         {listDisks: list, infoDisk4: failed(info, 1, nil)},
		"the info fails quietly": {listDisks: list, infoDisk4: answer{stdout: info.stdout, exit: 1}},
	} {
		card, err := macWithPrograms(t, answers).LentCard(t.Context())
		mustFailPlainly(t, name, card, err)
	}
}

// The answer about a disk must be about that whole disk.
func TestLentCardRefusesStrangeInfo(t *testing.T) {
	info := diskutil(t, "info-reader.plist")
	for name, strange := range map[string]answer{
		"not a property list":  {stdout: "Device / Media Name: Flipper SD Card Reader\n"},
		"about another disk":   changed(info, "<string>disk4</string>", "<string>disk5</string>"),
		"about no disk":        changed(info, "<key>DeviceIdentifier</key>", "<key>Device</key>"),
		"about a partition":    changed(info, "<key>WholeDisk</key>\n\t<true/>", "<key>WholeDisk</key>\n\t<false/>"),
		"not saying if whole":  changed(info, "<key>WholeDisk</key>\n\t<true/>", ""),
		"whole as a string":    changed(info, "<key>WholeDisk</key>\n\t<true/>", "<key>WholeDisk</key>\n\t<string>yes</string>"),
		"a name as a number":   named(t, "MediaName", "</string><integer>1</integer><string>"),
		"a dictionary missing": {stdout: `<plist version="1.0"><string>disk4</string></plist>`},
	} {
		mac := macWithPrograms(t, map[string]answer{listDisks: diskutil(t, "list-reader.plist"), infoDisk4: strange})
		card, err := mac.LentCard(t.Context())
		mustFailPlainly(t, name, card, err)
	}
}

// A mounted volume always has a name in Finder, also when the list has none: the
// name of its folder, such as NO NAME for a card without a label.
func TestLentCardNamesAVolumeWithoutName(t *testing.T) {
	list := changed(diskutil(t, "list-reader.plist"), "<string>/Volumes/Flipper_SD</string>", "<string>/Volumes/NO NAME</string>")
	for name, list := range map[string]answer{
		"an empty name": changed(list, "<key>VolumeName</key>\n\t\t\t\t\t<string>Flipper_SD</string>", "<key>VolumeName</key>\n\t\t\t\t\t<string></string>"),
		"no name":       changed(list, "<key>VolumeName</key>\n\t\t\t\t\t<string>Flipper_SD</string>", ""),
	} {
		mac := macWithPrograms(t, map[string]answer{listDisks: list, infoDisk4: diskutil(t, "info-reader.plist")})
		want := usb.Card{Disk: "disk4", Volume: "NO NAME", MountPoint: "/Volumes/NO NAME"}
		if card, err := mac.LentCard(t.Context()); err != nil || card == nil || *card != want {
			t.Errorf("%s: LentCard = %+v, %v, want %+v", name, card, err, want)
		}
	}
}

func TestLentCardFindsTheReader(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{
		listDisks: diskutil(t, "list-reader.plist"),
		infoDisk4: diskutil(t, "info-reader.plist"),
	})
	if card, err := mac.LentCard(t.Context()); err != nil || card == nil || *card != lentCard {
		t.Errorf("LentCard = %+v, %v, want %+v", card, err, lentCard)
	}
}

const openCard = "/usr/bin/open -- /Volumes/Flipper_SD"

func TestOpenCardShowsItInFinder(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{openCard: {}})
	if err := mac.OpenCard(t.Context(), lentCard); err != nil {
		t.Errorf("OpenCard = %v, want no error", err)
	}
}

// open starts apps and opens web addresses, so it gets only plain folders.
func TestOpenCardOnlyOpensPlainFolders(t *testing.T) {
	for _, mountPoint := range []string{"", "/Volumes/Evil.app", "/Applications", "-a", "https://example.com/", "/Volumes/Flipper_SD/inner"} {
		card := lentCard
		card.MountPoint = mountPoint
		err := macWithPrograms(t, nil).OpenCard(t.Context(), card)
		mustFailPlainly(t, "open "+mountPoint, nil, err)
	}
}

func TestOpenCardReportsAFailure(t *testing.T) {
	for name, failure := range map[string]answer{
		"doesn't start": {err: errors.New("no such program")},
		"fails":         {exit: 1, stderr: "The file /Volumes/Flipper_SD does not exist.\n"},
	} {
		err := macWithPrograms(t, map[string]answer{openCard: failure}).OpenCard(t.Context(), lentCard)
		mustFailPlainly(t, name, nil, err)
	}
}

const ejectDisk4 = "/usr/sbin/diskutil eject disk4"

// Right before the eject, the disk is still the reader's. Its identifier could
// belong to another disk by now.
func TestEjectCardEjectsTheReader(t *testing.T) {
	mac := macWithPrograms(t, map[string]answer{infoDisk4: diskutil(t, "info-reader.plist"), ejectDisk4: {stdout: "Disk disk4 ejected\n"}})
	if err := mac.EjectCard(t.Context(), lentCard); err != nil {
		t.Errorf("EjectCard = %v, want no error", err)
	}
}

func TestEjectCardRefusesStrangeIdentifiers(t *testing.T) {
	for _, disk := range []string{"", "-disk4", "disk4s1", "disk4; rm", "/dev/disk4", "disk04"} {
		card := lentCard
		card.Disk = disk
		err := macWithPrograms(t, nil).EjectCard(t.Context(), card)
		mustFailPlainly(t, "eject "+disk, nil, err)
	}
}

func TestEjectCardLeavesOtherDisksAlone(t *testing.T) {
	for name, info := range map[string]answer{
		"another disk now":   named(t, "MediaName", "Generic Flash Disk", "IORegistryEntryName", "Generic Flash Disk Media"),
		"a strange answer":   {stdout: "disk4\n"},
		"no answer":          {exit: 1},
		"about another disk": changed(diskutil(t, "info-reader.plist"), "<string>disk4</string>", "<string>disk5</string>"),
	} {
		err := macWithPrograms(t, map[string]answer{infoDisk4: info}).EjectCard(t.Context(), lentCard)
		mustFailPlainly(t, name, nil, err)
	}
}

// A program that uses a file on the card stops the eject. What diskutil says then
// names the volume and the program.
func TestEjectCardReportsARefusal(t *testing.T) {
	for name, failure := range map[string]answer{
		"refused":       {exit: 1, stderr: "Unmount of disk4 failed: at least one volume could not be unmounted\nUnmount was dissented by PID 4711 (Preview)\n"},
		"doesn't start": {err: errors.New("no such program")},
		"takes long":    {err: context.DeadlineExceeded},
	} {
		mac := macWithPrograms(t, map[string]answer{infoDisk4: diskutil(t, "info-reader.plist"), ejectDisk4: failure})
		mustFailPlainly(t, name, nil, mac.EjectCard(t.Context(), lentCard))
	}
}

func FuzzLentCard(f *testing.F) {
	for _, name := range []string{"list-none.plist", "list-reader.plist", "list-two.plist", "list-whole.plist", "list-partitions.plist", "list-odd-name.plist"} {
		list, err := os.ReadFile("../../testdata/diskutil/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(list), "")
	}
	info, err := os.ReadFile("../../testdata/diskutil/info-reader.plist")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(`<plist><dict><key>AllDisksAndPartitions</key><array><dict><key>DeviceIdentifier</key><string>disk4</string></dict></array></dict></plist>`, string(info))
	f.Add(`<plist><dict><key>AllDisksAndPartitions</key><array><dict/></array></dict></plist>`, `<plist><dict/></plist>`)
	f.Fuzz(func(t *testing.T, list, info string) {
		asked := map[string]bool{}
		mac := &host{run: func(_ context.Context, _ string, args ...string) (string, string, int, error) {
			if args[0] == "info" {
				if asked[args[2]] || !wholeDisk.MatchString(args[2]) {
					t.Errorf("asked about %q", args[2])
				}
				asked[args[2]] = true
				return strings.ReplaceAll(info, "disk4", args[2]), "", 0, nil
			}
			return list, "", 0, nil
		}}
		card, err := mac.LentCard(t.Context())
		switch {
		case err != nil && (card != nil || !strings.HasPrefix(err.Error(), "machost: ")):
			t.Errorf("LentCard = %+v, %v", card, err)
		case card != nil && (!asked[card.Disk] || card.MountPoint != "" && !plainFolder(card.MountPoint)):
			t.Errorf("LentCard found %+v, which it didn't check", card)
		}
	})
}
