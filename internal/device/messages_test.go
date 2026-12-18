package device

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

// People read these texts, so the test shows each one as it appears.
func TestMessages(t *testing.T) {
	err := errors.New("console: the Flipper shows no prompt")
	const detail = "console: the Flipper shows no prompt"
	for _, test := range []struct {
		got  *Message
		want Message
	}{
		{msgNotFound(), Message{"not_found", "No Flipper found.",
			"Connect it with a data cable and unlock it. If an app such as Remote (USB) is open on it, close that app.", ""}},
		{msgPortInUse("screen"), Message{"port_in_use", "screen is using the Flipper.",
			"Quit it and this page will connect by itself.", ""}},
		{msgPortInUse(""), Message{"port_in_use", "Another program is using the Flipper.",
			"Quit it and this page will connect by itself.", ""}},
		{msgQFlipper(), Message{"qflipper", "qFlipper is open.",
			"Finish there, then quit it.", ""}},
		{msgCheckFailed(err), Message{"check_failed", "Your Mac didn't say whether another program is using the Flipper.",
			"This page keeps trying. If nothing changes, restart your Mac.", detail}},
		{msgNotAnswering(err), Message{"not_answering", "The Flipper isn't answering.",
			"It may be locked or waiting for a button press. If not, unplug it and plug it back in.", detail}},
		{msgOldFirmware("0.64.4"), Message{"old_firmware", "Firmware 0.64.4 is too old.",
			"Stop the manager, update with qFlipper, then start it again.", ""}},
		{msgUSBTaken("Remote (USB)"), Message{"usb_taken", "Remote (USB) is open on the Flipper and uses the USB connection.",
			"Close it on the Flipper and this page will connect by itself.", ""}},
		{msgUntestedFirmware("unlshd-080"), Message{"untested_firmware", "Not tested with firmware unlshd-080.",
			"Some things may not work.", ""}},
		{msgNoCard(), Message{"no_card", "There is no SD card in the Flipper.",
			"Insert the SD card to see your apps.", ""}},
		{msgNoApps(), Message{"no_apps", "The Flipper's apps are missing from the SD card.",
			"Stop the manager, run the firmware update again in qFlipper, then start the manager again.", ""}},
		{msgAppsFailed(err), Message{"apps_failed", "The app list couldn't be read.",
			"Refresh the list.", detail}},
		{msgLocked("NFC"), Message{"locked", "The Flipper is locked.",
			"Press Back three times quickly on the live screen, then open NFC again.", ""}},
		{msgCannotClose("Snake Game"), Message{"cannot_close", "Snake Game can't be closed from here.",
			"Press Back on the live screen until it closes.", ""}},
		{msgCannotClose(""), Message{"cannot_close", "The open app can't be closed from here.",
			"Press Back on the live screen until it closes.", ""}},
		{msgStartFailed("NFC", err), Message{"start_failed", "NFC couldn't start.",
			"It may not match your firmware. Stop the manager, update the app, then start the manager again.", detail}},
		{closedFor(msgAppMissing("NFC"), "Sub-GHz"), Message{"app_missing", "NFC is no longer on the SD card. Sub-GHz was closed.",
			"Choose another app.", ""}},
		{closedFor(msgStartFailed("NFC", err), ""), Message{"start_failed", "NFC couldn't start. The open app was closed.",
			"It may not match your firmware. Stop the manager, update the app, then start the manager again.", detail}},
		{msgStartFailedNoReason("NFC", err), Message{"start_failed", "NFC couldn't start.",
			"Restart the Flipper to free working memory: on the Flipper itself, hold Left and Back for 5 seconds. If that fails, stop the manager, update the app or the firmware, then start the manager again.", detail}},
		{msgNoMemory("NFC", err), Message{"no_memory", "The Flipper doesn't have enough working memory to open NFC.",
			"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.", detail}},
		{closedFor(msgNoMemory("NFC", err), "Sub-GHz"), Message{"no_memory", "The Flipper doesn't have enough working memory to open NFC. Sub-GHz was closed.",
			"Restart the Flipper: on the Flipper itself, hold Left and Back for 5 seconds. Then try again.", detail}},
		{msgAppMissing("NFC"), Message{"app_missing", "NFC is no longer on the SD card.",
			"Choose another app.", ""}},
		{msgBusy("NFC"), Message{"busy", "The Flipper is busy and can't open NFC now.",
			"Wait a moment, then try again.", ""}},
		{msgLaunchInterrupted("NFC", err), Message{"launch_interrupted", "The connection was lost while opening NFC.",
			"If NFC isn't open when the Flipper is back, open it again.", detail}},
		{msgLaunchInterrupted("NFC", nil), Message{"launch_interrupted", "The connection was lost while opening NFC.",
			"If NFC isn't open when the Flipper is back, open it again.", ""}},
		{msgUnexpected(err), Message{"unexpected", "The Flipper gave an answer the manager doesn't understand.",
			"Close the open app on the live screen, then try again.", detail}},
	} {
		if *test.got != test.want {
			t.Errorf("got\n\t%+v\nwant\n\t%+v", *test.got, test.want)
		}
	}
}

// A damaged Flipper can send a name that fills the page. With two names of 100
// characters, the longest message, start_failed without a reason after an app was
// closed, has 424.
func TestMessagesCutNamesWithoutEnd(t *testing.T) {
	endless := strings.Repeat("ä", 1<<20)
	for _, got := range []*Message{
		msgPortInUse(endless), msgOldFirmware(endless), msgUSBTaken(endless), msgUntestedFirmware(endless),
		msgLocked(endless), msgCannotClose(endless), closedFor(msgStartFailed(endless, nil), endless),
		closedFor(msgStartFailedNoReason(endless, nil), endless), closedFor(msgNoMemory(endless, nil), endless),
		msgAppMissing(endless), msgBusy(endless), msgLaunchInterrupted(endless, nil),
	} {
		if n := utf8.RuneCountInString(got.Text + got.Next); n < 100 || n > 450 || !utf8.ValidString(got.Text+got.Next) {
			t.Errorf("%s has %d characters, want the name cut after 100", got.Code, n)
		}
	}
}
