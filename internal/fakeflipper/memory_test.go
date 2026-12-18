package fakeflipper

import (
	"strconv"
	"testing"
	"testing/synctest"

	"google.golang.org/protobuf/proto"

	"flippermanager/internal/flipperpb"
)

// memoryReport is what free prints in the console of firmware 1.5.1, here with
// the numbers of the made-up Flipper. The manager reads the first and the fourth
// line.
func memoryReport(free, largest int) string {
	return "free\r\n" +
		"Free heap size: " + strconv.Itoa(free) + "\r\n" +
		"Total heap size: 190464\r\n" +
		"Minimum heap size: " + strconv.Itoa(free) + "\r\n" +
		"Maximum heap block: " + strconv.Itoa(largest) + "\r\n" +
		"Pool free: 4096\r\n" +
		"Maximum pool block: 4096\r\n" +
		"\r\n>: "
}

// After a restart, firmware 1.5.1 has one large block and a few small ones free.
func TestFreeAnswersInTheWordsOfTheFirmware(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := connect(t, New())
		m.text()
		if got, want := m.command("free"), memoryReport(136<<10, 132<<10); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

func TestFreeHeapAndLargestBlockAreSetSeparately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := connect(t, f)
		m.text()
		f.SetFreeHeap(150 << 10)
		if got, want := m.command("free"), memoryReport(150<<10, 132<<10); got != want {
			t.Errorf("after SetFreeHeap got %q, want %q", got, want)
		}
		f.SetLargestBlock(50 << 10)
		if got, want := m.command("free"), memoryReport(150<<10, 50<<10); got != want {
			t.Errorf("after SetLargestBlock got %q, want %q", got, want)
		}
	})
}

// An open app holds the block that it needed to load, until it closes.
func TestOpenAppHoldsTheBlockThatItNeeded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		m := connect(t, f)
		m.text()
		m.command(`loader open "/ext/apps/NFC/nfc.fap"`)
		if got, want := m.command("free"), memoryReport(30<<10, 26<<10); got != want {
			t.Errorf("with NFC open got %q, want %q", got, want)
		}
		f.ExitApp()
		f.OpenApp("Sub-GHz") // needs no memory of its own here
		if got, want := m.command("free"), memoryReport(136<<10, 132<<10); got != want {
			t.Errorf("with Sub-GHz open got %q, want %q", got, want)
		}
	})
}

// No block can be larger than all free memory, and an app can't load into one
// that isn't there.
func TestLargestBlockIsNeverMoreThanAllFreeMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetFreeHeap(110 << 10) // and the largest block stays at 132 KB
		m := connect(t, f)
		m.text()
		if got, want := m.command("free"), memoryReport(110<<10, 110<<10); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		m.startSession("start_rpc_session")
		m.request(start(3, "/ext/apps/NFC/nfc.fap"))
		if got, want := m.message(), answered(3, flipperpb.CommandStatus_ERROR_APP_CANT_START); !proto.Equal(got, want) {
			t.Errorf("NFC in a session with 100 KB free: got %v, want %v", got, want)
		}
	})
}

// An app that someone opens on the Flipper itself can take more than is free. It
// would have restarted a real one, but the numbers stay sensible.
func TestFreeMemoryIsNeverBelowNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := New()
		f.SetFreeHeap(50 << 10)
		f.SetLargestBlock(40 << 10)
		f.OpenApp("NFC")
		m := connect(t, f)
		m.text()
		if got, want := m.command("free"), memoryReport(0, 0); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}
