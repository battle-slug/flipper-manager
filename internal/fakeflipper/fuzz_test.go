package fakeflipper

import (
	"bytes"
	"testing"
	"testing/synctest"

	"flippermanager/internal/flipperpb"

	"google.golang.org/protobuf/encoding/protodelim"
)

// fuzzed returns a Flipper whose only app does not take the port away.
func fuzzed() *Flipper {
	f := New()
	f.SetApps([]App{{Path: "/ext/a.fap", Name: "A"}})
	return f
}

// checkRestart checks that a fresh console can be had whatever came before.
func (m *mac) checkRestart(banner string) {
	m.t.Helper()
	if err := m.conn.SetDTR(false); err != nil {
		m.t.Fatal(err)
	}
	old, _ := m.arrived()
	m.take(len(old))
	if err := m.conn.SetDTR(true); err != nil {
		m.t.Fatal(err)
	}
	if got := m.text(); got != banner {
		m.t.Errorf("after toggling DTR: got %q, want only the banner", got)
	}
}

func FuzzConsole(f *testing.F) {
	banner := recorded(f, "banner.bin")
	f.Add("loader info\rloader close\r\r\x03device_info\r")
	f.Add("start_rpc_session\r" + wire(f, ping(1, "a")) + "\x00 loader info\r")
	f.Fuzz(func(t *testing.T, input string) {
		synctest.Test(t, func(t *testing.T) {
			m := connect(t, fuzzed())
			m.text()
			m.write(input)
			m.checkRestart(banner)
		})
	})
}

func FuzzSession(f *testing.F) {
	banner := recorded(f, "banner.bin")
	f.Add("\x03\xff\xff\xff and more")
	f.Add(wire(f, event(1, 6, 5), event(2, -1, -1), startStream(3), event(4, ok, press), event(5, ok, short)))
	f.Add(wire(f, list(1, "/ext"), space(2, "/ext"), property(3, "pwrinfo"), start(4, "/ext/a.fap"), ping(5, "a")))
	f.Add(wire(f, &flipperpb.Main{Content: &flipperpb.Main_StopSession{}}) + "x")
	f.Fuzz(func(t *testing.T, input string) {
		synctest.Test(t, func(t *testing.T) {
			m := openSession(t, fuzzed())
			m.write(input)
			got, _ := m.arrived()
			// Only whole messages go out until the console is back.
			for rest := bytes.NewReader(got); rest.Len() > 0 && !bytes.HasPrefix(got[len(got)-rest.Len():], []byte(prompt)); {
				if err := protodelim.UnmarshalFrom(rest, &flipperpb.Main{}); err != nil {
					t.Fatalf("%v in %q", err, got)
				}
			}
			m.checkRestart(banner)
		})
	})
}
