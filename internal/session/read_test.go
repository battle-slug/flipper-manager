package session

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"flippermanager/internal/flipperpb"
)

const table = "/ext/apps_data/signal_scanner/2026-12-25_120339/stops.csv"

// asksForSize and asksForFile are the two requests of Read.
func asksForSize(id uint32) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_StorageStatRequest{StorageStatRequest: &flipperpb.StatRequest{Path: table}}}
}

func asksForFile(id uint32) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_StorageReadRequest{StorageReadRequest: &flipperpb.ReadRequest{Path: table}}}
}

func size(id, bytes uint32) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, Content: &flipperpb.Main_StorageStatResponse{
		StorageStatResponse: &flipperpb.StatResponse{File: &flipperpb.File{Size: bytes}},
	}}
}

// content is one part of a file.
func content(id uint32, more bool, data string) *flipperpb.Main {
	return &flipperpb.Main{CommandId: id, HasNext: more, Content: &flipperpb.Main_StorageReadResponse{
		StorageReadResponse: &flipperpb.ReadResponse{File: &flipperpb.File{Data: []byte(data)}},
	}}
}

// reading starts to read a file that has so many bytes, and may have 1,000.
func reading(t *testing.T, f *flipper, s *Session, bytes uint32) <-chan result[[]byte] {
	t.Helper()
	answer := background(func() ([]byte, error) { return s.Read(t.Context(), table, 1000) })
	f.mustGet(message(asksForSize(2)))
	f.send(message(size(2, bytes)))
	return answer
}

func TestReadCollectsAllParts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := reading(t, f, s, 7)
		f.mustGet(message(asksForFile(3)))
		// A table takes seconds. Only silence counts.
		for range 3 {
			time.Sleep(4 * time.Second)
			f.send(message(content(3, true, "ab")))
			mustStillWait(t, answer)
		}
		time.Sleep(4 * time.Second)
		f.send(message(content(3, false, "c")))
		if got, err := mustReturn(t, answer); string(got) != "abababc" || err != nil {
			t.Errorf("Read = %q, %v, want abababc", got, err)
		}
		mustRun(t, s)
	})
}

func TestReadOfAnEmptyFile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := reading(t, f, s, 0)
		f.send(message(content(3, false, "")))
		if got, err := mustReturn(t, answer); len(got) != 0 || err != nil {
			t.Errorf("Read = %q, %v, want nothing and no error", got, err)
		}
	})
}

// The Flipper sends a file as a whole and hears nothing meanwhile.
func TestReadDoesNotAskForAFileThatIsTooLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := reading(t, f, s, 1001)
		if got, err := mustReturn(t, answer); got != nil || err != ErrTooLong {
			t.Errorf("Read = %q, %v, want ErrTooLong", got, err)
		}
		f.mustGet("")
		mustRun(t, s)
	})
}

func TestAFileThatGrowsPastTheLimitEndsTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := reading(t, f, s, 1000)
		f.send(message(content(3, true, strings.Repeat("a", 1000))))
		mustStillWait(t, answer)
		f.send(message(content(3, true, "a")))
		if got, err := mustReturn(t, answer); got != nil || err == nil {
			t.Errorf("Read = %d bytes, %v, want an error", len(got), err)
		}
		mustEnd(t, s)
	})
}

func TestReadGivesUpAfterFiveSecondsOfSilence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := reading(t, f, s, 4)
		f.send(message(content(3, true, "ab")))
		time.Sleep(5*time.Second - time.Millisecond)
		mustStillWait(t, answer)
		time.Sleep(time.Millisecond)
		if got, err := mustReturn(t, answer); got != nil || err != ErrNoAnswer {
			t.Errorf("Read = %q, %v, want ErrNoAnswer", got, err)
		}
		f.send(message(content(3, false, "cd"))) // nobody waits for it any more
		mustRun(t, s)
	})
}

func TestReadEndsWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		ctx, cancel := context.WithCancel(t.Context())
		answer := background(func() ([]byte, error) { return s.Read(ctx, table, 1000) })
		synctest.Wait()
		f.send(message(size(2, 4)))
		cancel()
		if got, err := mustReturn(t, answer); got != nil || err != context.Canceled {
			t.Errorf("Read = %q, %v, want context.Canceled", got, err)
		}
	})
}

func TestReadErrorsThatACallerCanActOn(t *testing.T) {
	for answered, want := range map[flipperpb.CommandStatus]error{
		flipperpb.CommandStatus_ERROR_STORAGE_NOT_READY: ErrNoCard,
		flipperpb.CommandStatus_ERROR_STORAGE_INTERNAL:  ErrNoCard,
		flipperpb.CommandStatus_ERROR_STORAGE_NOT_EXIST: ErrNotFound,
	} {
		t.Run(answered.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := background(func() ([]byte, error) { return s.Read(t.Context(), table, 1000) })
				synctest.Wait()
				f.send(message(status(2, answered)))
				if got, err := mustReturn(t, answer); got != nil || err != want {
					t.Errorf("without a size, Read = %q, %v, want %v", got, err, want)
				}
			})
			synctest.Test(t, func(t *testing.T) {
				f, s := start(t)
				answer := reading(t, f, s, 4)
				f.send(message(content(3, true, "ab"), status(3, answered)))
				if got, err := mustReturn(t, answer); got != nil || err != want {
					t.Errorf("in the middle, Read = %q, %v, want %v", got, err, want)
				}
			})
		})
	}
}

func TestAFolderHasNoSize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := background(func() (int, error) { return s.Size(t.Context(), "/ext/apps") })
		synctest.Wait()
		f.send(message(&flipperpb.Main{CommandId: 2, Content: &flipperpb.Main_StorageStatResponse{
			StorageStatResponse: &flipperpb.StatResponse{File: &flipperpb.File{Type: flipperpb.File_DIR}},
		}}))
		if got, err := mustReturn(t, answer); got != 0 || err != ErrNotFound {
			t.Errorf("Size = %d, %v, want ErrNotFound", got, err)
		}
	})
}

func TestAPartWithoutContentIsAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, s := start(t)
		answer := reading(t, f, s, 4)
		f.send(message(status(3, flipperpb.CommandStatus_OK)))
		if got, err := mustReturn(t, answer); got != nil || err == nil || !strings.HasPrefix(err.Error(), "session: read a file: ") {
			t.Errorf("Read = %q, %v, want an error that names the request", got, err)
		}
	})
}
