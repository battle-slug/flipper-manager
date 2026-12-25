package web

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"flippermanager/internal/device"
	"flippermanager/internal/session"
	"flippermanager/internal/signals"
)

// Signals is what the Signal Scanner app has recorded. *signals.Library implements it.
type Signals interface {
	Folders(ctx context.Context) (signals.Folders, error)
	Contents(ctx context.Context, folder string) (signals.Contents, error)
	Recording(ctx context.Context, folder, file string) (signals.RecordingContents, error)
}

// readingLimit is how long a page waits at most for something on the SD card.
const readingLimit = 2 * time.Minute

// signals answers with something that the app has recorded: the list of folders, a
// folder, or a recording in it.
func (s *Server) signals(w http.ResponseWriter, r *http.Request) {
	folder, file, one := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/signals"), "/"), "/")
	// The server's own limits are for answers that are ready at once. It would also
	// take the end of its patience with the request for the end of the page. An error
	// here only means that the usual limits stay.
	limits := http.NewResponseController(w)
	_ = limits.SetReadDeadline(time.Time{})
	_ = limits.SetWriteDeadline(time.Now().Add(readingLimit + 10*time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), readingLimit)
	defer cancel()

	var answer any
	var err error
	switch {
	case one:
		answer, err = s.library.Recording(ctx, folder, file)
	case folder != "":
		answer, err = s.library.Contents(ctx, folder)
	default:
		answer, err = s.library.Folders(ctx)
	}
	if err != nil {
		answer = struct {
			Message device.Message `json:"message"`
		}{explain(err)}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer) // an error means that the browser is gone
}

// explain says in words why something on the SD card can't be shown.
func explain(err error) device.Message {
	for _, known := range []struct {
		err     error
		message device.Message
	}{
		{device.ErrNotReady, device.Message{Code: "not_ready", Text: "The Flipper can't be reached now, and the recordings are on its SD card.", Next: "The top of this page says what to do."}},
		{session.ErrNoCard, device.Message{Code: "no_card", Text: "There is no SD card in the Flipper.", Next: "The recordings are on the SD card. Put it in, with the metal contacts up."}},
		{session.ErrNotFound, device.Message{Code: "gone", Text: "This isn't on the SD card any more.", Next: "Go back to the list of folders."}},
		{signals.ErrNoName, device.Message{Code: "gone", Text: "Signal Scanner has nothing with this name.", Next: "Go back to the list of folders."}},
		{signals.ErrOtherVersion, device.Message{Code: "other_version", Text: "Another version of Signal Scanner has written this folder, and this manager doesn't know its columns.", Next: "Use the manager and the app from the same version of this project."}},
		{signals.ErrBroken, device.Message{Code: "broken", Text: "This recording isn't whole.", Next: "The Flipper probably stopped while it was saving. The other recordings are not affected."}},
		{session.ErrTooLong, device.Message{Code: "too_long", Text: "This table is longer than the manager can show.", Next: "Copy the folder to your Mac, and let the command signals of this project sum it up."}},
	} {
		if errors.Is(err, known.err) {
			return known.message
		}
	}
	return device.Message{
		Code: "unexpected", Text: "The SD card couldn't be read.", Next: "The page tries again by itself.",
		Detail: cmp.Or(err.Error(), "no reason given"),
	}
}
