package signals

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"flippermanager/internal/session"
)

// copied is a folder of the app on this Mac, in place of an SD card. No app is open
// on it, so nobody asks it for the time.
type copied struct {
	Card
	root *os.Root
}

// copiedName is what the library calls a copied folder, whatever its real name.
const copiedName = "2000-01-01_000000"

func (c copied) List(context.Context, string) ([]session.Entry, error) {
	return []session.Entry{{Name: copiedName, Dir: true}}, nil
}

func (c copied) Size(_ context.Context, file string) (int, error) {
	info, err := c.root.Stat(path.Base(file))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, session.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return int(info.Size()), nil
}

func (c copied) Read(ctx context.Context, file string, most int) ([]byte, error) {
	size, err := c.Size(ctx, file)
	if size > most {
		err = session.ErrTooLong
	}
	if err = cmp.Or(ctx.Err(), err); err != nil {
		return nil, err
	}
	return c.root.ReadFile(path.Base(file))
}

func (copied) AppOpen() bool { return false }

// Print reads a folder of the app that was copied from the SD card, and says what is
// in it: the bands, the devices that have a name, the strongest recordings that have
// none, and the numbers for the plan. It writes nothing to the disk.
func Print(ctx context.Context, out io.Writer, folder string, find Finder) error {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()
	if _, err := root.Stat("stops.csv"); err != nil {
		return err
	}
	library := NewLibrary(copied{root: root}, find)
	library.most = math.MaxInt
	c := Contents{Left: 1}
	for c.Left > 0 {
		if c, err = library.Contents(ctx, copiedName); err != nil {
			return fmt.Errorf("%s: %w", folder, err)
		}
		if c.Problem != "" {
			return errors.New(c.Problem)
		}
	}
	c.print(out, filepath.Base(folder))
	return nil
}

// band is what one band had.
type band struct{ stops, recordings, named int }

// sender is a model on one band.
type sender struct{ band, model string }

func (c Contents) print(out io.Writer, name string) {
	bands := map[string]*band{}
	senders := map[sender][]Signal{}
	unnamed := map[string][]Signal{}
	recordings, heard := 0, 0
	var broken []string
	for _, s := range slices.Backward(c.Signals) {
		if bands[s.Band] == nil {
			bands[s.Band] = &band{}
		}
		b := bands[s.Band]
		b.stops++
		if s.File != "" {
			heard += s.Length
		}
		switch s.State {
		case Broken:
			broken = append(broken, s.File)
			continue
		case Read:
		default:
			continue
		}
		recordings++
		b.recordings++
		if len(s.Devices) == 0 {
			unnamed[s.Band] = append(unnamed[s.Band], s)
			continue
		}
		b.named++
		for i, d := range s.Devices {
			if !slices.ContainsFunc(s.Devices[:i], func(other Device) bool { return other.Model == d.Model }) {
				key := sender{s.Band, d.Model}
				senders[key] = append(senders[key], s)
			}
		}
	}

	fmt.Fprintf(out, "%s: ", name)
	if c.Totals != nil {
		fmt.Fprintf(out, "%s, ", duration(c.Totals.MS))
	}
	fmt.Fprintf(out, "%d stops, %d recordings\n", len(c.Signals), recordings)
	if len(bands) > 0 {
		fmt.Fprintln(out, "\n    Band  Stops  Recordings  Named  Unknown")
	}
	for _, name := range slices.Sorted(maps.Keys(bands)) {
		b := bands[name]
		fmt.Fprintf(out, "%8s  %5d  %10d  %5d  %7d\n", name, b.stops, b.recordings, b.named, b.recordings-b.named)
	}
	if len(broken) > 0 {
		fmt.Fprintf(out, "Not whole: %s\n", strings.Join(broken, ", "))
	}
	if c.Bad > 0 {
		fmt.Fprintf(out, "Lines that make no sense: %d\n", c.Bad)
	}
	printSenders(out, senders)
	printUnnamed(out, unnamed)
	if c.Totals != nil {
		c.Totals.print(out, heard)
	}
}

func duration(ms int) string {
	minutes := ms / 60_000
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
}

// printSenders has a line for each model, the most frequent first. It says how many
// devices there are, but not their numbers.
func printSenders(out io.Writer, senders map[sender][]Signal) {
	if len(senders) == 0 {
		return
	}
	fmt.Fprintln(out, "\nNamed\n    Band  Recordings  Devices  Model")
	keys := slices.SortedFunc(maps.Keys(senders), func(a, b sender) int {
		return cmp.Or(len(senders[b])-len(senders[a]), cmp.Compare(a.band, b.band), cmp.Compare(a.model, b.model))
	})
	for _, key := range keys {
		ids := map[string]bool{}
		for _, s := range senders[key] {
			for _, d := range s.Devices {
				if d.Model == key.model {
					ids[d.id()] = true
				}
			}
		}
		fmt.Fprintf(out, "%8s  %10d  %7d  %s\n", key.band, len(senders[key]), len(ids), key.model)
	}
}

// id returns the device's own number, or nothing if it sends none.
func (d Device) id() string {
	for _, v := range d.Values {
		if v.Name == "id" {
			return string(v.Value)
		}
	}
	return ""
}

// printUnnamed has a line for each band, with the recordings that are the most
// worth a look: strong ones come from nearby.
func printUnnamed(out io.Writer, unnamed map[string][]Signal) {
	if len(unnamed) == 0 {
		return
	}
	const most = 5
	fmt.Fprintln(out, "\nUnknown, the strongest first")
	for _, name := range slices.Sorted(maps.Keys(unnamed)) {
		all := unnamed[name]
		slices.SortStableFunc(all, func(a, b Signal) int { return b.Strength - a.Strength })
		var texts []string
		for _, s := range all[:min(most, len(all))] {
			texts = append(texts, fmt.Sprintf("%s %d dBm, %s", s.File, s.Strength, s.Shape.Coding))
		}
		if len(all) > most {
			texts = append(texts, fmt.Sprintf("and %d more", len(all)-most))
		}
		fmt.Fprintf(out, "%8s  %s\n", name, strings.Join(texts, "; "))
	}
}

// print has the numbers that settle the plan's open questions. The recordings together
// last for heard ms, and all other time at stops was for nothing.
func (t Totals) print(out io.Writer, heard int) {
	total := float64(max(1, t.MS))
	fmt.Fprintf(out, "\nFor the plan\n"+
		"  A round            %5.1f ms  at most 15\n"+
		"  Stops              %5.1f %%   of the time\n"+
		"  ... for nothing    %5.1f %%   under 10\n"+
		"  Longest tuning     %5.2f ms\n"+
		"  Lost recordings    %5d\n"+
		"  Lowest free memory %5d KB  at least 24\n",
		float64(t.MS-t.Stopped)/float64(max(1, t.Rounds)),
		100*float64(t.Stopped)/total,
		100*float64(max(0, t.Stopped-heard))/total,
		float64(t.Tune)/1000, t.Lost, t.Least/1024)
}
