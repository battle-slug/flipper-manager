package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"flippermanager/internal/fakeflipper"
	"flippermanager/internal/fakesignals"
	"flippermanager/internal/usb"
)

// control changes the made-up Flipper as the lines of in say, until in ends. A
// line is a command and its value, such as "open NFC" or "plug off".
func control(in io.Reader, out io.Writer, fake *fakeflipper.Flipper, decoder *fakesignals.Decoder) {
	// either makes a command that is on unless its value is off.
	either := func(on, off func()) func(string) {
		return func(value string) {
			if value == "off" {
				off()
			} else {
				on()
			}
		}
	}
	set := func(change func(on bool)) func(string) {
		return either(func() { change(true) }, func() { change(false) })
	}
	var listening *fakesignals.Start // nil before the first "listen"
	save := func(files map[string]string) {
		for path, text := range files {
			fake.SetFile(path, text)
		}
	}
	commands := map[string]func(value string){
		"plug":     either(fake.Plug, fake.Unplug),
		"pin":      either(fake.LockWithPIN, fake.UnlockPIN),
		"lock":     set(fake.SetKeypadLock),
		"card":     set(fake.SetSDCard),
		"silent":   set(fake.SetSilent),
		"qflipper": set(fake.SetQFlipper),
		"open":     fake.OpenApp,
		"exit":     func(string) { fake.ExitApp() },
		"reader":   set(fake.SetReader),
		"watch":    set(fake.SetWatchApp),
		"refuse":   set(fake.RefuseLend),
		"eject":    func(string) { fake.Eject() },
		"firmware": fake.SetFirmware,
		// What the Mac makes of the lent card: its name in Finder, kept from the Mac
		// as while macOS asks about the accessory, unreadable, or in use by a program.
		"name":       fake.NameCard,
		"hide":       set(fake.HideCard),
		"unreadable": set(fake.SetCardUnreadable),
		"inuse":      set(fake.UseCard),
		"load": func(value string) {
			takes, _ := time.ParseDuration(value)
			fake.SetLoadTime(takes)
		},
		"battery": func(value string) {
			level, state, _ := strings.Cut(value, " ")
			percent, _ := strconv.Atoi(level)
			fake.SetBattery(percent, state)
		},
		"holder": func(program string) {
			if program == "" {
				fake.SetHolders()
			} else {
				fake.SetHolders(usb.Holder{PID: 1, Name: program})
			}
		},
		// Signal Scanner: what it has recorded on two days, a start of it, what it then
		// hears, and the program that names the devices.
		"evening": func(string) {
			fake.SetClock(fakesignals.Now)
			save(fakesignals.Evening())
		},
		"listen": func(string) {
			fake.OpenApp("Signal Scanner")
			listening = fakesignals.NewStart(fake.Clock())
			save(listening.Files())
		},
		"hear": func(name string) {
			if signal, ok := sounds[name]; ok && listening != nil {
				listening.Hear(fake.Clock().Sub(listening.Began()), signal)
				save(listening.Files())
			}
		},
		"rtl_433": decoder.Set,
		"show":    func(string) { json.NewEncoder(out).Encode(look(fake)) },
	}
	for lines := bufio.NewScanner(in); lines.Scan(); {
		name, value, _ := strings.Cut(lines.Text(), " ")
		if command := commands[name]; command != nil {
			command(value)
		} else {
			fmt.Fprintln(out, "Commands:", strings.Join(slices.Sorted(maps.Keys(commands)), ", "))
		}
	}
}

// sounds are what Signal Scanner can hear.
var sounds = map[string]fakesignals.Signal{
	"thermometer": fakesignals.Thermometer(21.5, 45),
	"remote":      fakesignals.Remote(),
	"garage":      fakesignals.Garage(0x9A3C51E6),
	"door":        fakesignals.Door(),
	"tyre":        fakesignals.Tyre(),
	"station":     fakesignals.Station(),
	"hiss":        fakesignals.Hiss(),
	"nothing":     fakesignals.Nothing("390.00"),
}

// received is what the Flipper got from the manager so far.
type received struct {
	Open      string   `json:"open"`    // the app that is open
	Started   []string `json:"started"` // the paths of all apps it should start
	Keys      []string `json:"keys"`    // all key events, such as "OK PRESS"
	Held      []string `json:"held"`    // the keys it takes for pressed
	Streaming bool     `json:"streaming"`
	Opened    []string `json:"opened"` // the folders that Finder was asked to show
}

func look(fake *fakeflipper.Flipper) received {
	now := received{
		Open:      fake.OpenAppName(),
		Started:   append([]string{}, fake.Started()...),
		Keys:      []string{},
		Held:      []string{},
		Streaming: fake.Streaming(),
		Opened:    append([]string{}, fake.Opened()...),
	}
	for _, event := range fake.KeyEvents() {
		now.Keys = append(now.Keys, fmt.Sprint(event.Key, " ", event.Type))
	}
	for _, key := range fake.HeldKeys() {
		now.Held = append(now.Held, key.String())
	}
	return now
}
