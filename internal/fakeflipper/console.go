package fakeflipper

import (
	_ "embed"
	"fmt"
	"strings"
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
	case "loader":
		return f.loader(args)
	}
	return "\x1b[31mcould not find command `" + command + "`, try `help`\x1b[0m"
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
	command, _, _ := strings.Cut(args, " ")
	switch {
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
