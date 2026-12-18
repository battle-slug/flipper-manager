package device

import (
	"cmp"
	"fmt"
)

// Every function below returns one message for people. The name of the program or
// of the open app can be empty, when nobody says it. All names and versions come
// from outside, so they are cut after 100 characters.

func msgNotFound() *Message {
	return &Message{
		Code: "not_found",
		Text: "No Flipper found.",
		Next: "Connect it with a data cable and unlock it. If an app such as Remote (USB) is open on it, close that app.",
	}
}

func msgPortInUse(program string) *Message {
	return &Message{
		Code: "port_in_use",
		Text: fmt.Sprintf("%.100s is using the Flipper.", cmp.Or(program, "Another program")),
		Next: "Quit it and this page will connect by itself.",
	}
}

func msgQFlipper() *Message {
	return &Message{
		Code: "qflipper",
		Text: "qFlipper is open.",
		Next: "Finish there, then quit it.",
	}
}

func msgCheckFailed(err error) *Message {
	return &Message{
		Code:   "check_failed",
		Text:   "Your Mac didn't say whether another program is using the Flipper.",
		Next:   "This page keeps trying. If nothing changes, restart your Mac.",
		Detail: detail(err),
	}
}

func msgNotAnswering(err error) *Message {
	return &Message{
		Code:   "not_answering",
		Text:   "The Flipper isn't answering.",
		Next:   "It may be locked or waiting for a button press. If not, unplug it and plug it back in.",
		Detail: detail(err),
	}
}

func msgOldFirmware(version string) *Message {
	return &Message{
		Code: "old_firmware",
		Text: fmt.Sprintf("Firmware %.100s is too old.", version),
		Next: "Stop the manager, update with qFlipper, then start it again.",
	}
}

func msgUSBTaken(app string) *Message {
	return &Message{
		Code: "usb_taken",
		Text: fmt.Sprintf("%.100s is open on the Flipper and uses the USB connection.", app),
		Next: "Close it on the Flipper and this page will connect by itself.",
	}
}

func msgUntestedFirmware(version string) *Message {
	return &Message{
		Code: "untested_firmware",
		Text: fmt.Sprintf("Not tested with firmware %.100s.", version),
		Next: "Some things may not work.",
	}
}

func msgNoCard() *Message {
	return &Message{
		Code: "no_card",
		Text: "There is no SD card in the Flipper.",
		Next: "Insert the SD card to see your apps.",
	}
}

func msgNoApps() *Message {
	return &Message{
		Code: "no_apps",
		Text: "The Flipper's apps are missing from the SD card.",
		Next: "Stop the manager, run the firmware update again in qFlipper, then start the manager again.",
	}
}

func msgAppsFailed(err error) *Message {
	return &Message{
		Code:   "apps_failed",
		Text:   "The app list couldn't be read.",
		Next:   "Refresh the list.",
		Detail: detail(err),
	}
}

func msgLocked(app string) *Message {
	return &Message{
		Code: "locked",
		Text: "The Flipper is locked.",
		Next: fmt.Sprintf("Press Back three times quickly on the live screen, then open %.100s again.", app),
	}
}

func msgCannotClose(openName string) *Message {
	return &Message{
		Code: "cannot_close",
		Text: fmt.Sprintf("%.100s can't be closed from here.", cmp.Or(openName, "The open app")),
		Next: "Press Back on the live screen until it closes.",
	}
}

// msgStartFailed is for a start that the loader refused for a reason other than
// memory: the file is broken or doesn't match the firmware.
func msgStartFailed(app string, err error) *Message {
	return &Message{
		Code:   "start_failed",
		Text:   fmt.Sprintf("%.100s couldn't start.", app),
		Next:   "It may not match your firmware. Stop the manager, update the app, then start the manager again.",
		Detail: detail(err),
	}
}

// msgStartFailedNoReason is for a start that failed without a reason that the
// manager knows: a session gives none, and the console's answer may be in other
// words. Too little free memory is the likeliest one, and a restart frees it. An
// app that doesn't match the firmware comes next.
func msgStartFailedNoReason(app string, err error) *Message {
	return &Message{
		Code:   "start_failed",
		Text:   fmt.Sprintf("%.100s couldn't start.", app),
		Next:   "Restart the Flipper to free working memory: " + restart + ". If that fails, stop the manager, update the app or the firmware, then start the manager again.",
		Detail: detail(err),
	}
}

// msgNoMemory is for a start that the loader refused for lack of memory, or for an
// app that the console opened but that left too little memory for the live
// screen. After hours of use the Flipper has no block left that is large enough
// for an app such as NFC. "Working" tells this memory from the SD card's free
// space, which the page shows too.
func msgNoMemory(app string, err error) *Message {
	return &Message{
		Code:   "no_memory",
		Text:   fmt.Sprintf("The Flipper doesn't have enough working memory to open %.100s.", app),
		Next:   "Restart the Flipper: " + restart + ". Then try again.",
		Detail: detail(err),
	}
}

// restart says how to restart the Flipper, as docs.flipper.net/basics/reboot does.
// The page has buttons of the same names next to the message, but only the
// Flipper's own buttons can restart it.
const restart = "on the Flipper itself, hold Left and Back for 5 seconds"

// closedFor adds to a message that ends a launch the note that an app was closed
// for that launch.
func closedFor(message *Message, openName string) *Message {
	message.Text += fmt.Sprintf(" %.100s was closed.", cmp.Or(openName, "The open app"))
	return message
}

func msgAppMissing(app string) *Message {
	return &Message{
		Code: "app_missing",
		Text: fmt.Sprintf("%.100s is no longer on the SD card.", app),
		Next: "Choose another app.",
	}
}

func msgBusy(app string) *Message {
	return &Message{
		Code: "busy",
		Text: fmt.Sprintf("The Flipper is busy and can't open %.100s now.", app),
		Next: "Wait a moment, then try again.",
	}
}

// msgLaunchInterrupted does not say that the app is closed. What the Flipper was
// told before the connection was lost, it still does.
func msgLaunchInterrupted(app string, err error) *Message {
	return &Message{
		Code:   "launch_interrupted",
		Text:   fmt.Sprintf("The connection was lost while opening %.100s.", app),
		Next:   fmt.Sprintf("If %.100s isn't open when the Flipper is back, open it again.", app),
		Detail: detail(err),
	}
}

func msgUnexpected(err error) *Message {
	return &Message{
		Code:   "unexpected",
		Text:   "The Flipper gave an answer the manager doesn't understand.",
		Next:   "Close the open app on the live screen, then try again.",
		Detail: detail(err),
	}
}

// detail returns the text of an error. It is empty without one, such as when the
// Mac has slept.
func detail(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
