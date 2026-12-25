package signals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Decoder knows devices by their signals.
type Decoder interface {
	Version() string
	// Devices returns who sent a recording, and nothing if it doesn't know.
	Devices(ctx context.Context, r Recording) ([]Device, error)
}

// Finder looks for a decoder. Without one it returns nil and no error. The error
// says why one that is there doesn't work.
type Finder func(ctx context.Context) (Decoder, error)

// Device is what a decoder takes a recording for.
type Device struct {
	Model   string  `json:"model"`
	Decoder string  `json:"decoder"`       // the decoder's description of the devices that it knows by this signal
	Own     bool    `json:"own,omitempty"` // the manager itself has read the message, and not rtl_433
	Times   int     `json:"times"`         // how often the same message was in the recording
	Values  []Value `json:"values"`        // all that the message says
}

// Value is one thing that a device sent.
type Value struct {
	Name  string          `json:"name"` // as temperature_C
	Value json.RawMessage `json:"value"`
}

// rtl433 is the program rtl_433. It is under the GPL, so this project calls it and
// has none of its code.
type rtl433 struct {
	path    string
	version string
	about   map[int]string // its decoders in its own words, by their numbers
}

// answerLimit is how long rtl_433 may take. It needs some hundredths of a second.
const answerLimit = 5 * time.Second

// FindRTL433 returns a finder for the program rtl_433. It takes the first of these
// that is there, and asks it only once what it knows.
func FindRTL433(programs ...string) Finder {
	var mu sync.Mutex
	var found *rtl433
	var built time.Time
	return func(ctx context.Context) (Decoder, error) {
		mu.Lock()
		defer mu.Unlock()
		for _, path := range programs {
			info, err := os.Stat(path)
			if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
				continue
			}
			if found == nil || found.path != path || !info.ModTime().Equal(built) {
				program, err := openRTL433(ctx, path)
				if err != nil {
					return nil, err
				}
				found, built = program, info.ModTime()
			}
			return found, nil
		}
		return nil, nil
	}
}

// Programs returns where rtl_433 can be: in the folders of the path, and in those of
// Homebrew, which are not in the path of a program that Finder starts.
func Programs() (programs []string) {
	for _, folder := range append(filepath.SplitList(os.Getenv("PATH")), "/opt/homebrew/bin", "/usr/local/bin") {
		if filepath.IsAbs(folder) {
			programs = append(programs, filepath.Join(folder, "rtl_433"))
		}
	}
	return programs
}

var (
	versionLine = regexp.MustCompile(`(?m)^rtl_433 version (\S+)`)
	aboutLine   = regexp.MustCompile(`(?m)^\s*\[(\d+)\]\*?\s+(.+?)\s*$`)
)

func openRTL433(ctx context.Context, path string) (*rtl433, error) {
	program := &rtl433{path: path, about: map[int]string{}}
	said, err := program.run(ctx, nil, "-R", "help")
	if err != nil {
		return nil, err
	}
	version := versionLine.FindSubmatch(said)
	if version == nil {
		return nil, errors.New("rtl_433 doesn't say its version")
	}
	program.version = string(version[1])
	for _, line := range aboutLine.FindAllSubmatch(said, -1) {
		if number, err := strconv.Atoi(string(line[1])); err == nil {
			program.about[number] = string(line[2])
		}
	}
	return program, nil
}

// run runs the program with this input and returns all that it says.
func (p *rtl433) run(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()
	// It must not take the settings that someone may have on this Mac.
	command := exec.CommandContext(ctx, p.path, append([]string{"-c", "/dev/null"}, args...)...)
	command.Stdin = bytes.NewReader(input)
	said, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("rtl_433: %w: %.200s", err, bytes.TrimSpace(said))
	}
	return said, nil
}

func (p *rtl433) Version() string { return p.version }

// Devices gives rtl_433 the samples through a pipe.
func (p *rtl433) Devices(ctx context.Context, r Recording) ([]Device, error) {
	said, err := p.run(ctx, r.Samples(), "-r", "cs16:-", "-s", strconv.Itoa(sampleRate), "-F", "json", "-M", "protocol")
	if err != nil {
		return nil, err
	}
	devices := []Device{}
	for line := range bytes.Lines(said) {
		if line[0] != '{' {
			continue
		}
		device, err := p.read(line)
		if err != nil {
			return nil, fmt.Errorf("rtl_433 said %.200q: %w", line, err)
		}
		if device.Model == "" {
			continue
		}
		devices = hear(devices, device)
	}
	return devices, nil
}

// hear adds a device, or counts it once more. Most devices send the same message
// several times.
func hear(devices []Device, device Device) []Device {
	if i := slices.IndexFunc(devices, device.says); i >= 0 {
		devices[i].Times++
		return devices
	}
	return append(devices, device)
}

// read reads one message of rtl_433, in which the order of the values matters.
func (p *rtl433) read(line []byte) (Device, error) {
	device := Device{Times: 1, Values: []Value{}}
	in := json.NewDecoder(bytes.NewReader(line))
	_, err := in.Token() // the opening brace
	for err == nil && in.More() {
		var name json.Token
		var value json.RawMessage
		if name, err = in.Token(); err == nil {
			err = in.Decode(&value)
		}
		switch text := strings.Trim(string(value), `"`); name {
		case "time":
		case "model":
			device.Model = text
		case "protocol":
			number, _ := strconv.Atoi(text)
			device.Decoder = p.about[number]
		default:
			device.Values = append(device.Values, Value{fmt.Sprint(name), value})
		}
	}
	return device, err
}

// says reports whether another device says the same.
func (d Device) says(other Device) bool {
	return d.Model == other.Model && slices.EqualFunc(d.Values, other.Values, func(a, b Value) bool {
		return a.Name == b.Name && bytes.Equal(a.Value, b.Value)
	})
}
