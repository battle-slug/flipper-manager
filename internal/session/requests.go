package session

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"flippermanager/internal/flipperpb"
)

// Errors that a caller can act on.
var (
	// ErrNoAnswer means the Flipper did not answer in time.
	ErrNoAnswer = errors.New("session: the Flipper does not answer")
	// ErrNoCard means the Flipper has no SD card that it can read.
	ErrNoCard = errors.New("session: the Flipper has no SD card that it can read")
	// ErrNotFound means there is nothing at the path on the Flipper.
	ErrNotFound = errors.New("session: nothing found at this path on the Flipper")
	// ErrTooLong means that a file is longer than the caller wants.
	ErrTooLong = errors.New("session: this file on the Flipper is too long")
	// ErrAppOpen means another app is open.
	ErrAppOpen = errors.New("session: another app is open")
	// ErrAppCantStart means the Flipper could not load the app.
	ErrAppCantStart = errors.New("session: the app cannot start")
)

// Battery is the charge of the battery.
type Battery struct {
	Level int    // percent
	State string // charging, charged or discharging
}

// Storage is the space on the SD card, in bytes.
type Storage struct{ Total, Free uint64 }

// Entry is a file or folder on the SD card.
type Entry struct {
	Name string
	Dir  bool
}

// StartScreen makes the Flipper send a frame whenever its screen changes. The
// first one may come before StartScreen returns.
func (s *Session) StartScreen(ctx context.Context) error {
	_, err := s.ask(ctx, "start the screen stream", &flipperpb.Main{Content: &flipperpb.Main_GuiStartScreenStreamRequest{GuiStartScreenStreamRequest: &flipperpb.StartScreenStreamRequest{}}})
	return err
}

// StopScreen ends what StartScreen started.
func (s *Session) StopScreen(ctx context.Context) error {
	_, err := s.ask(ctx, "stop the screen stream", &flipperpb.Main{Content: &flipperpb.Main_GuiStopScreenStreamRequest{GuiStopScreenStreamRequest: &flipperpb.StopScreenStreamRequest{}}})
	return err
}

// SendKey sends a key event and returns once it is written. If the Flipper
// refuses the event, the session ends.
func (s *Session) SendKey(key flipperpb.InputKey, event flipperpb.InputType) error {
	request := &flipperpb.Main{Content: &flipperpb.Main_GuiSendInputEventRequest{GuiSendInputEventRequest: &flipperpb.SendInputEventRequest{Key: key, Type: event}}}
	return s.send(s.life, request, func(reply *flipperpb.Main) error {
		// After a refused event nobody knows which keys the Flipper takes for
		// pressed.
		return checkStatus("send a key", reply)
	})
}

// AppOpen reports whether an app is open. While one is loading, the Flipper keeps
// the answer back, so it may take 15 seconds.
func (s *Session) AppOpen(ctx context.Context) (bool, error) {
	const name = "check for an open app"
	ctx, cancel := context.WithTimeoutCause(ctx, 15*time.Second, ErrNoAnswer)
	defer cancel()
	reply, err := s.exchange(ctx, name, &flipperpb.Main{Content: &flipperpb.Main_AppLockStatusRequest{AppLockStatusRequest: &flipperpb.LockStatusRequest{}}})
	if err != nil {
		return false, err
	}
	answer := reply[0].GetAppLockStatusResponse()
	if answer == nil {
		return false, wrongContent(name)
	}
	return answer.GetLocked(), nil
}

// Locked reports whether the Flipper is locked.
func (s *Session) Locked(ctx context.Context) (bool, error) {
	_, err := s.ask(ctx, "check the lock", &flipperpb.Main{Content: &flipperpb.Main_DesktopIsLockedRequest{DesktopIsLockedRequest: &flipperpb.IsLockedRequest{}}})
	if statusOf(err) == flipperpb.CommandStatus_ERROR {
		return false, nil // this is how the Flipper says that it is not locked
	}
	return err == nil, err
}

// StartApp starts the app in a file on the SD card, with args as its argument, or
// none if args is empty. Loading can take seconds, so only ctx limits the wait.
// Meanwhile the Flipper answers no other request.
func (s *Session) StartApp(ctx context.Context, path, args string) error {
	_, err := s.exchange(ctx, "start an app", &flipperpb.Main{Content: &flipperpb.Main_AppStartRequest{AppStartRequest: &flipperpb.StartRequest{Name: path, Args: args}}})
	switch statusOf(err) {
	case flipperpb.CommandStatus_ERROR_APP_SYSTEM_LOCKED:
		return ErrAppOpen
	case flipperpb.CommandStatus_ERROR_APP_CANT_START:
		return ErrAppCantStart
	case flipperpb.CommandStatus_ERROR_INVALID_PARAMETERS:
		return ErrNotFound
	}
	return err
}

// SetClock sets the Flipper's clock to the date and time that t shows in its zone.
// The Flipper itself knows no zones.
func (s *Session) SetClock(ctx context.Context, t time.Time) error {
	clock := &flipperpb.DateTime{
		Hour: uint32(t.Hour()), Minute: uint32(t.Minute()), Second: uint32(t.Second()),
		Day: uint32(t.Day()), Month: uint32(t.Month()), Year: uint32(t.Year()),
		Weekday: uint32(t.Weekday()+6)%7 + 1, // Monday is 1 there, and Sunday 7
	}
	_, err := s.ask(ctx, "set the clock", &flipperpb.Main{Content: &flipperpb.Main_SystemSetDatetimeRequest{SystemSetDatetimeRequest: &flipperpb.SetDateTimeRequest{Datetime: clock}}})
	return err
}

// Clock returns the date and time that the Flipper's clock shows, as if it were UTC.
func (s *Session) Clock(ctx context.Context) (time.Time, error) {
	const name = "read the clock"
	reply, err := s.ask(ctx, name, &flipperpb.Main{Content: &flipperpb.Main_SystemGetDatetimeRequest{SystemGetDatetimeRequest: &flipperpb.GetDateTimeRequest{}}})
	if err != nil {
		return time.Time{}, err
	}
	clock := reply[0].GetSystemGetDatetimeResponse().GetDatetime()
	if clock == nil {
		return time.Time{}, wrongContent(name)
	}
	return time.Date(int(clock.GetYear()), time.Month(clock.GetMonth()), int(clock.GetDay()),
		int(clock.GetHour()), int(clock.GetMinute()), int(clock.GetSecond()), 0, time.UTC), nil
}

// Battery returns how full the battery is.
func (s *Session) Battery(ctx context.Context) (Battery, error) {
	const name = "read the battery"
	reply, err := s.ask(ctx, name, &flipperpb.Main{Content: &flipperpb.Main_PropertyGetRequest{PropertyGetRequest: &flipperpb.GetRequest{Key: "pwrinfo"}}})
	if err != nil {
		return Battery{}, err
	}
	values := make(map[string]string)
	for _, part := range reply {
		property := part.GetPropertyGetResponse() // the last part has none, which reads as an empty key
		values[property.GetKey()] = property.GetValue()
	}
	level, err := strconv.ParseUint(values["charge.level"], 10, 64)
	if err != nil || level > 100 {
		return Battery{}, wrongContent(name)
	}
	switch state := values["charge.state"]; state {
	case "charging", "charged", "discharging":
		return Battery{Level: int(level), State: state}, nil
	}
	return Battery{}, wrongContent(name)
}

// Storage returns the space on the SD card.
func (s *Session) Storage(ctx context.Context) (Storage, error) {
	const name = "read the space on the SD card"
	reply, err := s.ask(ctx, name, &flipperpb.Main{Content: &flipperpb.Main_StorageInfoRequest{StorageInfoRequest: &flipperpb.InfoRequest{Path: "/ext"}}})
	if err != nil {
		return Storage{}, storageError(err)
	}
	answer := reply[0].GetStorageInfoResponse()
	if answer == nil || answer.GetFreeSpace() > answer.GetTotalSpace() {
		return Storage{}, wrongContent(name)
	}
	return Storage{Total: answer.GetTotalSpace(), Free: answer.GetFreeSpace()}, nil
}

// List returns what is in a folder. The Flipper leaves out names with characters
// outside ASCII. If the SD card is pulled out meanwhile, the list may be too short,
// because the Flipper takes that for the end of the folder.
func (s *Session) List(ctx context.Context, dir string) ([]Entry, error) {
	const name = "list a folder"
	reply, err := s.ask(ctx, name, &flipperpb.Main{Content: &flipperpb.Main_StorageListRequest{StorageListRequest: &flipperpb.ListRequest{Path: dir}}})
	if err != nil {
		return nil, storageError(err)
	}
	var entries []Entry
	for _, part := range reply {
		answer := part.GetStorageListResponse()
		if answer == nil {
			return nil, wrongContent(name)
		}
		for _, file := range answer.GetFile() {
			entries = append(entries, Entry{Name: file.GetName(), Dir: file.GetType() == flipperpb.File_DIR})
		}
	}
	return entries, nil
}

// Size returns how many bytes a file has. For the Flipper a folder is something
// else, so its path is ErrNotFound.
func (s *Session) Size(ctx context.Context, path string) (int, error) {
	const name = "read the size of a file"
	reply, err := s.ask(ctx, name, &flipperpb.Main{Content: &flipperpb.Main_StorageStatRequest{StorageStatRequest: &flipperpb.StatRequest{Path: path}}})
	if err != nil {
		return 0, storageError(err)
	}
	file := reply[0].GetStorageStatResponse().GetFile()
	switch {
	case file == nil:
		return 0, wrongContent(name)
	case file.GetType() == flipperpb.File_DIR:
		return 0, ErrNotFound
	}
	return int(file.GetSize()), nil
}

// Read returns what is in a file, if that is not more than most bytes. The Flipper
// can only send a file as a whole, and answers nothing else meanwhile. While
// another program on the Flipper has the file open, it waits, and answers nothing
// either.
func (s *Session) Read(ctx context.Context, path string, most int) ([]byte, error) {
	const name = "read a file"
	size, err := s.Size(ctx, path)
	if err != nil {
		return nil, err
	}
	if size > most {
		return nil, ErrTooLong
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	silence := time.AfterFunc(answerLimit, func() { cancel(ErrNoAnswer) })
	defer silence.Stop()
	data, understood := make([]byte, 0, size), true
	err = s.receive(ctx, name, &flipperpb.Main{Content: &flipperpb.Main_StorageReadRequest{StorageReadRequest: &flipperpb.ReadRequest{Path: path}}}, func(part *flipperpb.Main) error {
		silence.Reset(answerLimit)
		answer := part.GetStorageReadResponse()
		understood = understood && answer != nil
		data = append(data, answer.GetFile().GetData()...)
		if len(data) > most { // it has grown, or the Flipper is no Flipper
			return errors.New("session: the Flipper sent a file that is too long")
		}
		return nil
	})
	switch {
	case err != nil:
		return nil, storageError(err)
	case !understood:
		return nil, wrongContent(name)
	}
	return data, nil
}

func wrongContent(request string) error {
	return fmt.Errorf("session: %s: the Flipper's answer makes no sense", request)
}

// storageError gives the statuses that a caller can act on their own errors.
func storageError(err error) error {
	switch statusOf(err) {
	case flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY,
		// The Flipper needs about a second to notice that the card was pulled
		// out. Until then, reading from it fails like this.
		flipperpb.CommandStatus_ERROR_STORAGE_INTERNAL:
		return ErrNoCard
	case flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST:
		return ErrNotFound
	}
	return err
}
