package fakeflipper

import (
	_ "embed"
	"fmt"
	"strings"

	"flippermanager/internal/flipperpb"
)

//go:embed recorded/banner.bin
var banner string

//go:embed recorded/device_info.bin
var deviceInfo string

const (
	prompt = "\r\n>: "
	ctrlC  = 0x03
	// maxLine is far more than any command needs.
	maxLine = 256
)

// typeIn handles a byte of input the way the Flipper's text console does.
func (l *line) typeIn(b byte) {
	switch {
	case b == '\r':
		command, args, _ := strings.Cut(strings.TrimSpace(string(l.typed)), " ")
		l.typed = nil
		switch command {
		case "":
			l.out = []byte(prompt)
		case "start_rpc_session":
			l.session, l.out = &session{}, []byte("\r\n")
		case "loader":
			// The thread that loads apps answers this command, and loader open only once
			// it has loaded the app.
			l.out, l.later = []byte("\r\n"), []byte(l.f.loader(args)+prompt)
		default:
			l.out = []byte("\r\n" + l.f.answer(command, args) + prompt)
		}
	case b == ctrlC:
		l.typed, l.out = nil, []byte("^C"+prompt)
	case b >= ' ' && b <= '~':
		if len(l.typed) < maxLine {
			l.typed = append(l.typed, b)
		}
		l.out = []byte{b}
	}
}

// answer returns what a console command prints.
func (f *Flipper) answer(command, args string) string {
	switch command {
	case "device_info":
		return f.withFirmware(strings.TrimSuffix(strings.TrimPrefix(deviceInfo, "device_info\r\n"), prompt))
	case "free":
		return f.memoryReport()
	}
	return "\x1b[31mcould not find command `" + command + "`, try `help`\x1b[0m"
}

// totalHeap is all memory that firmware 1.5.1 has for the heap, in use or free.
const totalHeap = 186 << 10

// memoryReport returns what free prints, in the words of firmware 1.5.1. The made-up
// Flipper keeps no history, so the lowest point of free memory is now. Its pool is
// made up too.
func (f *Flipper) memoryReport() string {
	free, largest := f.memory()
	return fmt.Sprintf("Free heap size: %d\r\n"+
		"Total heap size: %d\r\n"+
		"Minimum heap size: %d\r\n"+
		"Maximum heap block: %d\r\n"+
		"Pool free: 4096\r\n"+
		"Maximum pool block: 4096\r\n", free, totalHeap, free, largest)
}

// withFirmware puts the configured version into a recorded text.
func (f *Flipper) withFirmware(text string) string {
	return strings.ReplaceAll(text, "1.5.1", f.firmware)
}

const oldLoaderUsage = "Usage:\r\n" +
	"loader <cmd> <args>\r\n" +
	"Cmd list:\r\n" +
	"\tlist\t - List available applications\r\n" +
	"\topen <Application Name:string>\t - Open application by name\r\n"

const loaderUsage = oldLoaderUsage +
	"\tinfo\t - Show loader state\r\n" +
	"\tclose\t - Close the current application\r\n" +
	"\tsignal <signal:number> [arg:hex]\t - Send a signal with an optional argument\r\n"

func (f *Flipper) loader(args string) string {
	// loader close came with firmware 0.104.0.
	var major, minor int
	if n, _ := fmt.Sscanf(f.firmware, "%d.%d", &major, &minor); n == 2 && major == 0 && minor < 104 {
		return oldLoaderUsage
	}
	app := f.app
	command, rest, _ := strings.Cut(args, " ")
	switch {
	case command == "open":
		return f.open(rest)
	case command != "info" && command != "close":
		return loaderUsage
	case app == nil:
		return "No application is running\r\n"
	case command == "info":
		return "Application \"" + app.Name + "\" is running\r\n"
	case app.Manual:
		return "Application \"" + app.Name + "\" has to be closed manually\r\n"
	}
	f.after(app.CloseTakes, func() {
		if f.app == app {
			f.app = nil
		}
	})
	return "Application \"" + app.Name + "\" was closed\r\n"
}

// open starts an app as loader open does, and returns what that prints. Like the
// Flipper, it takes a name in quotes, or else up to the first space.
func (f *Flipper) open(args string) string {
	args = strings.TrimSpace(args)
	name, _, _ := strings.Cut(args, " ")
	if quoted, ok := strings.CutPrefix(args, `"`); ok {
		name, _, _ = strings.Cut(quoted, `"`)
	}
	f.started = append(f.started, name)
	result, reason := f.load(name, "")
	switch result {
	case flipperpb.CommandStatus_OK:
		return ""
	case flipperpb.CommandStatus_ERROR_APP_SYSTEM_LOCKED: // never while one loads, because the command waits for that
		return `Loader is locked, please close the "` + f.app.Name + "\" first\r\n"
	case flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS:
		return `Application "` + name + "\" not found\r\n"
	}
	return "Preload failed, " + name + ": " + reason + "\r\n"
}
