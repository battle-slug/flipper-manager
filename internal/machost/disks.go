package machost

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"flippermanager/internal/usb"
)

const diskutilPath = "/usr/sbin/diskutil"

// errStrange is diskutil's answer when it makes no sense here.
var errStrange = errors.New("machost: diskutil gave an answer that makes no sense")

// LentCard finds the SD card that a Flipper lends to the Mac.
func (h *host) LentCard(ctx context.Context) (*usb.Card, error) {
	list, err := h.call(ctx, diskutilPath, "list", "-plist", "external", "physical")
	if err != nil {
		return nil, err
	}
	disks, err := readList(list)
	if err != nil {
		return nil, err
	}
	var cards []*usb.Card
	for _, disk := range disks {
		reader, err := h.isReader(ctx, disk.Disk)
		if err != nil {
			return nil, err
		}
		if reader {
			cards = append(cards, disk)
		}
	}
	switch len(cards) {
	case 0:
		return nil, nil
	case 1:
		return cards[0], nil
	}
	return nil, errors.New("machost: the Mac shows more than one lent card")
}

// isReader asks the Mac whether a whole disk is the SD Card Reader's.
func (h *host) isReader(ctx context.Context, disk string) (bool, error) {
	info, err := h.call(ctx, diskutilPath, "info", "-plist", disk)
	if err != nil {
		return false, err
	}
	root, err := readPlist(info)
	if err != nil {
		return false, err
	}
	var r reader
	about := r.dict(root)
	same := r.text(about["DeviceIdentifier"]) == disk && r.boolean(about["WholeDisk"])
	named := readerName(r.text(about["MediaName"])) || readerName(r.text(about["IORegistryEntryName"]))
	if r.bad || !same {
		return false, errStrange
	}
	return named, nil
}

// call runs one of the Mac's own programs that exits with 0 when it has worked.
// What it says when it fails can name disks, volumes or the user, so it stays here.
func (h *host) call(ctx context.Context, program string, args ...string) (string, error) {
	out, _, exit, err := h.run(ctx, program, args...)
	if err != nil {
		return "", fmt.Errorf("machost: run %s: %w", path.Base(program), err)
	}
	if exit != 0 {
		return "", fmt.Errorf("machost: %s failed with exit code %d", path.Base(program), exit)
	}
	return out, nil
}

// readerName reports whether a disk's name comes from the SD Card Reader's
// INQUIRY strings, vendor "Flipper" and product "SD Card Reader". macOS can add
// "Media". Apple's own card reader has the same product name, so the vendor must
// be there.
func readerName(name string) bool {
	return name == "Flipper SD Card Reader" || name == "Flipper SD Card Reader Media"
}

// Disk identifiers, such as disk4 and its partition disk4s1. diskutil takes them
// as arguments, so nothing else may pass.
var (
	wholeDisk = regexp.MustCompile(`^disk(?:0|[1-9][0-9]{0,3})$`)
	partition = regexp.MustCompile(`^(disk(?:0|[1-9][0-9]{0,3}))s[1-9][0-9]{0,3}$`)
)

// readList reads diskutil's list of whole disks and the volumes on them.
func readList(list string) ([]*usb.Card, error) {
	root, err := readPlist(list)
	if err != nil {
		return nil, err
	}
	var r reader
	var disks []*usb.Card
	for _, entry := range r.array(r.dict(root)["AllDisksAndPartitions"]) {
		whole := r.dict(entry)
		disk := &usb.Card{Disk: r.text(whole["DeviceIdentifier"])}
		if !wholeDisk.MatchString(disk.Disk) {
			return nil, errStrange
		}
		// Without a partition table, the whole disk has the volume.
		volumes := []map[string]node{whole}
		for _, n := range r.array(whole["Partitions"]) {
			volume := r.dict(n)
			if of := partition.FindStringSubmatch(r.text(volume["DeviceIdentifier"])); of == nil || of[1] != disk.Disk {
				return nil, errStrange
			}
			volumes = append(volumes, volume)
		}
		var mountPoint string
		disk.Volume, mountPoint = r.mounted(volumes)
		if plainFolder(mountPoint) {
			disk.MountPoint = mountPoint
		}
		disks = append(disks, disk)
	}
	if r.bad {
		return nil, errStrange
	}
	return disks, nil
}

// plainFolder reports whether open shows a mount point as a folder in Finder: a
// name right in /Volumes, where macOS mounts external disks, without a dot. With
// a dot the name can end like a bundle, which open starts, such as an app.
func plainFolder(mountPoint string) bool {
	name, ok := strings.CutPrefix(mountPoint, "/Volumes/")
	return ok && name != "" && !strings.ContainsAny(name, "/.")
}

// node is an element of an XML property list, as diskutil prints with -plist.
type node struct {
	XMLName xml.Name
	Text    string `xml:",chardata"`
	Nodes   []node `xml:",any"`
}

// readPlist returns the value in a property list.
func readPlist(text string) (node, error) {
	var root node
	if err := xml.Unmarshal([]byte(text), &root); err != nil || root.XMLName.Local != "plist" || len(root.Nodes) != 1 {
		return node{}, errStrange
	}
	return root.Nodes[0], nil
}

// reader reads values from a property list. It notes a value of another type than
// it expects. A value that isn't there counts as empty.
type reader struct{ bad bool }

// dict returns the values of a dictionary by their keys, which take turns with them.
func (r *reader) dict(n node) map[string]node {
	if n.XMLName.Local != "dict" || len(n.Nodes)%2 != 0 {
		r.bad = true
		return nil
	}
	values := make(map[string]node)
	for i := 0; i < len(n.Nodes); i += 2 {
		if key := n.Nodes[i]; key.XMLName.Local != "key" || len(key.Nodes) != 0 {
			r.bad = true
		}
		values[n.Nodes[i].Text] = n.Nodes[i+1]
	}
	return values
}

// mounted returns the name and mount point of the first of these volumes that the
// Mac has mounted.
func (r *reader) mounted(volumes []map[string]node) (name, mountPoint string) {
	for _, volume := range volumes {
		if mountPoint := r.text(volume["MountPoint"]); mountPoint != "" {
			return cmp.Or(r.text(volume["VolumeName"]), path.Base(mountPoint)), mountPoint
		}
	}
	return "", ""
}

func (r *reader) array(n node) []node {
	switch n.XMLName.Local {
	case "array":
		return n.Nodes
	case "": // not there
	default:
		r.bad = true
	}
	return nil
}

func (r *reader) boolean(n node) bool {
	switch n.XMLName.Local {
	case "true":
		return true
	case "false", "": // "" when not there
	default:
		r.bad = true
	}
	return false
}

func (r *reader) text(n node) string {
	switch {
	case n.XMLName.Local == "string" && len(n.Nodes) == 0:
		return n.Text
	case n.XMLName.Local != "": // there, with another type
		r.bad = true
	}
	return ""
}

// OpenCard shows the card's files in Finder.
func (h *host) OpenCard(ctx context.Context, card usb.Card) error {
	if !plainFolder(card.MountPoint) {
		return errors.New("machost: Finder can't show this card's files")
	}
	_, err := h.call(ctx, "/usr/bin/open", "--", card.MountPoint)
	return err
}

// EjectCard ejects the card, as Finder does. Its disk can have gone since the card
// was found and its identifier been given to another disk, so EjectCard asks first.
func (h *host) EjectCard(ctx context.Context, card usb.Card) error {
	if !wholeDisk.MatchString(card.Disk) {
		return errors.New("machost: this is no disk to eject")
	}
	reader, err := h.isReader(ctx, card.Disk)
	if err != nil {
		return err
	}
	if !reader {
		return errors.New("machost: the disk is not the lent card any more")
	}
	_, err = h.call(ctx, diskutilPath, "eject", card.Disk)
	return err
}
