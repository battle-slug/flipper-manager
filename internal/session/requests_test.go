package session

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
	"flippermanager/internal/usb"
)

func TestReplyWithoutTheExpectedContentIsAnError(t *testing.T) {
	for name, request := range map[string]func(context.Context, *Session) error{
		"check for an open app":         func(ctx context.Context, s *Session) error { _, err := s.AppOpen(ctx); return err },
		"read the space on the SD card": func(ctx context.Context, s *Session) error { _, err := s.Storage(ctx); return err },
		"list a folder":                 func(ctx context.Context, s *Session) error { _, err := s.List(ctx, "/ext"); return err },
		"read the size of a file":       func(ctx context.Context, s *Session) error { _, err := s.Size(ctx, "/ext/a"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (any, error) { return nil, request(t.Context(), s) })
				synctest.Wait()
				f.send(message(status(2, flipperpb.CommandStatus_OK)))
				if _, err := mustReturn(t, answer); err == nil || !strings.HasPrefix(err.Error(), "session: "+name+": ") {
					t.Errorf("got %v, want an error that names the request", err)
				}
			})
		})
	}
}

// The protocol cannot carry such a path. The error must come at once, because
// waiting for a reply would be pointless.
func TestPathThatIsNotTextIsAnError(t *testing.T) {
	for name, request := range map[string]func(*Session) error{
		"List":     func(s *Session) error { _, err := s.List(context.Background(), "/ext/\xff"); return err },
		"Read":     func(s *Session) error { _, err := s.Read(context.Background(), "/ext/\xff", 1); return err },
		"StartApp": func(s *Session) error { return s.StartApp(context.Background(), "/ext/apps/\xff.fap", "") },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (any, error) { return nil, request(s) })
				f.mustGet("")
				if _, err := mustReturn(t, answer); err == nil || !strings.HasPrefix(err.Error(), "session: ") {
					t.Errorf("%s = %v, want a session error", name, err)
				}
				mustRun(t, s)
			})
		})
	}
}

func TestStartScreenToleratesFramesBeforeItsReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (any, error) { return nil, s.StartScreen(t.Context()) })
		f.mustGet("\x05\x08\x02\xa2\x01\x00") // field 20, empty
		desktop := screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_desktop.bin"))
		f.send(message(desktop))
		mustStillWait(t, answer)
		f.send(message(status(2, flipperpb.CommandStatus_OK), desktop))
		if _, err := mustReturn(t, answer); err != nil {
			t.Errorf("StartScreen = %v, want nil", err)
		}
		if len(f.frames) != 2 {
			t.Errorf("got %d frames, want both", len(f.frames))
		}
	})
}

func TestStopScreenWaitsForTheReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (any, error) { return nil, s.StopScreen(t.Context()) })
		f.mustGet("\x05\x08\x02\xaa\x01\x00") // field 21, empty
		f.send(message(screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_desktop.bin"))))
		mustStillWait(t, answer)
		f.send(message(status(2, flipperpb.CommandStatus_OK)))
		if _, err := mustReturn(t, answer); err != nil {
			t.Errorf("StopScreen = %v, want nil", err)
		}
	})
}

func TestSendKeyDoesNotWaitForTheReply(t *testing.T) {
	for _, test := range []struct {
		key   flipperpb.InputKey
		event flipperpb.InputType
		want  string // field 23 with key and type, where 0 is left out
	}{
		{flipperpb.InputKey_UP, flipperpb.InputType_PRESS, "\x05\x08\x02\xba\x01\x00"},
		{flipperpb.InputKey_OK, flipperpb.InputType_PRESS, "\x07\x08\x02\xba\x01\x02\x08\x04"},
		{flipperpb.InputKey_BACK, flipperpb.InputType_LONG, "\x09\x08\x02\xba\x01\x04\x08\x05\x10\x03"},
	} {
		t.Run(test.key.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				if err := s.SendKey(test.key, test.event); err != nil {
					t.Errorf("SendKey = %v, want nil", err)
				}
				f.mustGet(test.want)
				mustRun(t, s)
			})
		})
	}
}

// After a refused key event nobody knows which keys the Flipper takes for
// pressed.
func TestRefusedKeyEndsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		if err := s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS); err != nil {
			t.Errorf("first SendKey = %v, want nil", err)
		}
		f.send(message(status(2, flipperpb.CommandStatus_OK)))
		mustRun(t, s)

		if err := s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_RELEASE); err != nil {
			t.Errorf("second SendKey = %v, want nil", err)
		}
		f.send(message(status(3, flipperpb.CommandStatus_ERROR_BUSY)))
		mustEnd(t, s)
		if want := "session: send a key: the Flipper answered ERROR_BUSY"; fmt.Sprint(s.Err()) != want {
			t.Errorf("Err = %v, want %q", s.Err(), want)
		}
	})
}

func TestSendKeyFailsWhenThePortIsGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		f.unplug()
		if err := s.SendKey(flipperpb.InputKey_OK, flipperpb.InputType_PRESS); err != usb.ErrGone {
			t.Errorf("SendKey = %v, want ErrGone", err)
		}
	})
}

func TestAppOpenAsksTheFlipper(t *testing.T) {
	for _, open := range []bool{true, false} {
		t.Run(strconv.FormatBool(open), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (bool, error) { return s.AppOpen(t.Context()) })
				f.mustGet("\x05\x08\x02\x8a\x01\x00") // field 17, empty
				mustStillWait(t, answer)
				f.send(message(appLockStatus(2, open)))
				if got, err := mustReturn(t, answer); got != open || err != nil {
					t.Errorf("AppOpen = %v, %v, want %v", got, err, open)
				}
			})
		})
	}
}

// The Flipper answers OK when it is locked and ERROR when it is not.
func TestLockedReadsTheStatus(t *testing.T) {
	for _, test := range []struct {
		status flipperpb.CommandStatus
		locked bool
		err    string
	}{
		{flipperpb.CommandStatus_OK, true, "<nil>"},
		{flipperpb.CommandStatus_ERROR, false, "<nil>"},
		{flipperpb.CommandStatus_ERROR_BUSY, false, "session: check the lock: the Flipper answered ERROR_BUSY"},
	} {
		t.Run(test.status.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (bool, error) { return s.Locked(t.Context()) })
				f.mustGet("\x05\x08\x02\x92\x04\x00") // field 66, empty
				f.send(message(status(2, test.status)))
				if locked, err := mustReturn(t, answer); locked != test.locked || fmt.Sprint(err) != test.err {
					t.Errorf("Locked = %v, %v, want %v, %v", locked, err, test.locked, test.err)
				}
			})
		})
	}
}

func TestStartAppSendsThePathWithoutArguments(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (any, error) { return nil, s.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap", "") })
		f.mustGet("\x1c\x08\x02\x82\x01\x17\x0a\x15/ext/apps/NFC/nfc.fap") // field 16 with the name only
		mustStillWait(t, answer)
		f.send(message(status(2, flipperpb.CommandStatus_OK)))
		if _, err := mustReturn(t, answer); err != nil {
			t.Errorf("StartApp = %v, want nil", err)
		}
	})
}

// The SD Card Reader lends the card at once when it gets "lend".
func TestStartAppSendsItsArgument(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (any, error) {
			return nil, s.StartApp(t.Context(), "/ext/apps/USB/sd_card_reader.fap", "lend")
		})
		f.mustGet("\x2d\x08\x02\x82\x01\x28\x0a\x20/ext/apps/USB/sd_card_reader.fap\x12\x04lend") // field 16 with the name and field 2
		mustStillWait(t, answer)
		f.send(message(status(2, flipperpb.CommandStatus_OK)))
		if _, err := mustReturn(t, answer); err != nil {
			t.Errorf("StartApp = %v, want nil", err)
		}
	})
}

// Loading an app from the SD card can take longer than any other request.
func TestStartAppWaitsAsLongAsItsContextAllows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, s := start(t)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		answer := background(func() (any, error) { return nil, s.StartApp(ctx, "/ext/apps/NFC/nfc.fap", "") })
		time.Sleep(time.Minute - time.Millisecond)
		mustStillWait(t, answer)
		time.Sleep(time.Millisecond)
		if _, err := mustReturn(t, answer); err != context.DeadlineExceeded {
			t.Errorf("StartApp = %v, want context.DeadlineExceeded", err)
		}
		mustRun(t, s)
	})
}

// See rpc_system_app_start_process in rpc_app.c.
func TestStartAppErrorsThatACallerCanActOn(t *testing.T) {
	for answered, want := range map[flipperpb.CommandStatus]error{
		flipperpb.CommandStatus_ERROR_APP_SYSTEM_LOCKED:  ErrAppOpen,
		flipperpb.CommandStatus_ERROR_APP_CANT_START:     ErrAppCantStart,
		flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS: ErrNotFound,
	} {
		t.Run(answered.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (any, error) { return nil, s.StartApp(t.Context(), "/ext/apps/NFC/nfc.fap", "") })
				synctest.Wait()
				f.send(message(status(2, answered)))
				if _, err := mustReturn(t, answer); err != want {
					t.Errorf("StartApp = %v, want %v", err, want)
				}
				mustRun(t, s)
			})
		})
	}
}

// properties are the messages that answer a request for properties: one for each
// value, given as key and value in turn, and an empty one as the end.
func properties(id uint32, values ...string) []*flipperpb.Main {
	var reply []*flipperpb.Main
	for pair := range slices.Chunk(values, 2) {
		reply = append(reply, &flipperpb.Main{CommandId: id, HasNext: true, Content: &flipperpb.Main_PropertyGetResponse{
			PropertyGetResponse: &flipperpb.GetResponse{Key: pair[0], Value: pair[1]},
		}})
	}
	return append(reply, status(id, flipperpb.CommandStatus_OK))
}

func TestBatteryReadsLevelAndState(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (Battery, error) { return s.Battery(t.Context()) })
		f.mustGet("\x0e\x08\x02\xea\x03\x09\x0a\x07pwrinfo") // field 61 with the key
		f.send(message(properties(2,
			"format.major", "2",
			"format.minor", "1",
			"charge.level", "83",
			"charge.state", "discharging",
			"charge.voltage.limit", "4200",
			"battery.voltage", "3900",
			"battery.current", "-100",
			"battery.temp", "25",
			"battery.health", "100",
			"capacity.remain", "1600",
			"capacity.full", "2000",
			"capacity.design", "2100",
		)...))
		got, err := mustReturn(t, answer)
		if want := (Battery{Level: 83, State: "discharging"}); got != want || err != nil {
			t.Errorf("Battery = %+v, %v, want %+v", got, err, want)
		}
	})
}

func TestBatteryAcceptsOnlyValuesThatMakeSense(t *testing.T) {
	for _, test := range []struct {
		name   string
		values []string
		want   Battery // empty if it must be an error
	}{
		{"empty battery", []string{"charge.level", "0", "charge.state", "charging"}, Battery{0, "charging"}},
		{"full battery", []string{"charge.level", "100", "charge.state", "charged"}, Battery{100, "charged"}},
		{"more than full", []string{"charge.level", "101", "charge.state", "charged"}, Battery{}},
		{"less than empty", []string{"charge.level", "-1", "charge.state", "charging"}, Battery{}},
		{"no number", []string{"charge.level", "half", "charge.state", "charging"}, Battery{}},
		{"too big a number", []string{"charge.level", "99999999999999999999", "charge.state", "charging"}, Battery{}},
		{"unknown state", []string{"charge.level", "50", "charge.state", "<b>full</b>"}, Battery{}},
		{"no level", []string{"charge.state", "charging"}, Battery{}},
		{"no state", []string{"charge.level", "50"}, Battery{}},
		{"nothing", nil, Battery{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (Battery, error) { return s.Battery(t.Context()) })
				synctest.Wait()
				f.send(message(properties(2, test.values...)...))
				got, err := mustReturn(t, answer)
				if got != test.want || (err != nil) != (test.want == Battery{}) {
					t.Errorf("Battery = %+v, %v, want %+v", got, err, test.want)
				}
				if err != nil && !strings.HasPrefix(err.Error(), "session: read the battery: ") {
					t.Errorf("Battery = %v, want an error that names the request", err)
				}
			})
		})
	}
}

func TestStorageReportsTheSpaceOnTheCard(t *testing.T) {
	for name, want := range map[string]Storage{
		"used card":  {Total: 32_000_000_000, Free: 31_000_000_000}, // too big for 32 bits
		"full card":  {Total: 32_000_000_000, Free: 0},
		"empty card": {Total: 32_000_000_000, Free: 32_000_000_000},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (Storage, error) { return s.Storage(t.Context()) })
				f.mustGet("\x0b\x08\x02\xe2\x01\x06\x0a\x04/ext") // field 28 with the path
				f.send(message(&flipperpb.Main{CommandId: 2, Content: &flipperpb.Main_StorageInfoResponse{
					StorageInfoResponse: &flipperpb.InfoResponse{TotalSpace: want.Total, FreeSpace: want.Free},
				}}))
				if got, err := mustReturn(t, answer); got != want || err != nil {
					t.Errorf("Storage = %+v, %v, want %+v", got, err, want)
				}
			})
		})
	}
}

// Whoever shows the used space subtracts one number from the other.
func TestStorageWithMoreFreeThanTotalSpaceIsAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (Storage, error) { return s.Storage(t.Context()) })
		synctest.Wait()
		f.send(message(&flipperpb.Main{CommandId: 2, Content: &flipperpb.Main_StorageInfoResponse{
			StorageInfoResponse: &flipperpb.InfoResponse{TotalSpace: 1000, FreeSpace: 1001},
		}}))
		if got, err := mustReturn(t, answer); got != (Storage{}) || err == nil {
			t.Errorf("Storage = %+v, %v, want an error", got, err)
		}
	})
}

// The firmware answers NOT_READY without a card, and INTERNAL in the first
// second after it was pulled out, see storage_ext.c.
func TestStorageWithoutACard(t *testing.T) {
	for _, answered := range []flipperpb.CommandStatus{
		flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY,
		flipperpb.CommandStatus_ERROR_STORAGE_INTERNAL,
	} {
		t.Run(answered.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() (Storage, error) { return s.Storage(t.Context()) })
				synctest.Wait()
				f.send(message(status(2, answered)))
				if got, err := mustReturn(t, answer); got != (Storage{}) || err != ErrNoCard {
					t.Errorf("Storage = %+v, %v, want ErrNoCard", got, err)
				}
			})
		})
	}
}

// listing is one part of a folder listing.
func listing(id uint32, more bool, files ...*flipperpb.File) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, HasNext: more, Content: &flipperpb.Main_StorageListResponse{
		StorageListResponse: &flipperpb.ListResponse{File: files},
	}}
}

func TestListNamesFilesAndFolders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() ([]Entry, error) { return s.List(t.Context(), "/ext/apps") })
		f.mustGet("\x0f\x08\x02\x3a\x0b\x0a\x09/ext/apps") // field 7 with the path
		f.send(message(listing(2, false,
			&flipperpb.File{Type: flipperpb.File_DIR, Name: "NFC"},
			&flipperpb.File{Name: "Manifest", Size: 85120},
		)))
		got, err := mustReturn(t, answer)
		if want := []Entry{{"NFC", true}, {"Manifest", false}}; !slices.Equal(got, want) || err != nil {
			t.Errorf("List = %v, %v, want %v", got, err, want)
		}
	})
}

func TestListCollectsAllParts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() ([]Entry, error) { return s.List(t.Context(), "/ext/apps/Games") })
		synctest.Wait()
		f.send(message(listing(2, true, &flipperpb.File{Name: "snake_game.fap"}, &flipperpb.File{Name: "tetris.fap"})))
		f.send(message(
			screenFrame(flipperpb.ScreenOrientation_HORIZONTAL, recorded(t, "frame_desktop.bin")),
			listing(2, true, &flipperpb.File{Name: "doom.fap"}),
		))
		mustStillWait(t, answer)
		f.send(message(listing(2, false, &flipperpb.File{Name: "2048.fap"})))
		got, err := mustReturn(t, answer)
		want := []Entry{{"snake_game.fap", false}, {"tetris.fap", false}, {"doom.fap", false}, {"2048.fap", false}}
		if !slices.Equal(got, want) || err != nil {
			t.Errorf("List = %v, %v, want %v", got, err, want)
		}
	})
}

func TestListOfAnEmptyFolderIsEmpty(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() ([]Entry, error) { return s.List(t.Context(), "/ext/apps") })
		synctest.Wait()
		f.send("\x04\x08\x02\x42\x00") // a listing without files
		if got, err := mustReturn(t, answer); len(got) != 0 || err != nil {
			t.Errorf("List = %v, %v, want nothing and no error", got, err)
		}
	})
}

func TestListErrorsThatACallerCanActOn(t *testing.T) {
	for answered, want := range map[flipperpb.CommandStatus]error{
		flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY: ErrNoCard,
		flipperpb.CommandStatus_ERROR_STORAGE_INTERNAL:  ErrNoCard,
		flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST: ErrNotFound,
	} {
		t.Run(answered.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() ([]Entry, error) { return s.List(t.Context(), "/ext/apps") })
				synctest.Wait()
				f.send(message(status(2, answered)))
				if got, err := mustReturn(t, answer); got != nil || err != want {
					t.Errorf("List = %v, %v, want %v", got, err, want)
				}
			})
		})
	}
}

func TestListThatEndsWithAnErrorIsAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() ([]Entry, error) { return s.List(t.Context(), "/ext/apps") })
		synctest.Wait()
		f.send(message(
			listing(2, true, &flipperpb.File{Name: "a.fap"}),
			status(2, flipperpb.CommandStatus_ERROR_STORAGE_INTERNAL),
		))
		if got, err := mustReturn(t, answer); got != nil || err != ErrNoCard {
			t.Errorf("List = %v, %v, want ErrNoCard", got, err)
		}
	})
}
