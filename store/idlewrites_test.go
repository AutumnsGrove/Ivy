package store

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// mirrorBytesWritten runs fn and returns how large the mirror's WAL grew. The WAL
// is emptied first and automatic checkpoints are off, so it holds exactly the pages
// fn wrote and 0 means it wrote nothing at all.
func mirrorBytesWritten(t *testing.T, dbs *DBs, fn func() error) int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := dbs.Mirror.Write.ExecContext(ctx, `PRAGMA wal_autocheckpoint = 0`); err != nil {
		t.Fatalf("disable autocheckpoint: %v", err)
	}
	var busy, logged, moved int
	if err := dbs.Mirror.Write.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logged, &moved); err != nil || busy != 0 {
		t.Fatalf("empty the WAL: busy=%d err=%v", busy, err)
	}
	if err := fn(); err != nil {
		t.Fatalf("measured write: %v", err)
	}
	info, err := os.Stat(filepath.Join(dbs.Dir, "mirror.db-wal"))
	if err != nil {
		t.Fatalf("stat WAL: %v", err)
	}
	return info.Size()
}

// seedHeavyThreads puts n one-message conversations in acct-1, each with a body of
// bodySize bytes in its row, and returns the threads that describe them.
func seedHeavyThreads(t *testing.T, dbs *DBs, n, bodySize int) []Thread {
	t.Helper()
	seedAccount(t, dbs, "acct-1")
	seedFolder(t, dbs, "acct-1", "folder-1")
	threads := make([]Thread, n)
	for i := range n {
		id := fmt.Sprintf("m%02d", i)
		at := threadBase.Add(time.Duration(i) * time.Minute)
		if err := dbs.UpsertMessage(context.Background(), Message{
			ID: id, AccountID: "acct-1", FolderID: "folder-1", UID: uidFor(id), ContentKey: "ck:" + id,
			Subject: "Subject " + id, Date: at, RawBlob: bytes.Repeat([]byte("x"), bodySize),
			From: Address{Name: "Sender", Address: id + "@example.test"},
		}); err != nil {
			t.Fatalf("seed %s: %v", id, err)
		}
		threads[i] = Thread{
			ID: "ck:" + id, AccountID: "acct-1", RootMessageID: "<" + id + "@x>",
			SubjectNorm: "Subject " + id, LastDate: at, MessageIDs: []string{id},
		}
	}
	return threads
}

// Every sync pass re-threads the whole account, and most passes find nothing new.
// A message row carries its body, so rewriting thread_id rewrites the body with it:
// doing that for every row wrote the whole mailbox to disk every five minutes, about
// 30 GB a day on the board's SD card (N54).
func TestReplaceThreadsWritesNothingWhenNothingChanged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbs := openTemp(t)
	threads := seedHeavyThreads(t, dbs, 20, 64<<10)
	// An undated conversation without a root or subject stores NULLs, which must
	// compare equal to the empty values it is proposed with.
	seedThreadMessage(t, dbs, "acct-1", "folder-1", "bare", "", "", "", "", time.Time{})
	threads = append(threads, Thread{ID: "ck:bare", AccountID: "acct-1", MessageIDs: []string{"bare"}})
	if err := dbs.ReplaceThreads(ctx, "acct-1", threads); err != nil {
		t.Fatalf("ReplaceThreads: %v", err)
	}

	if n := mirrorBytesWritten(t, dbs, func() error { return dbs.ReplaceThreads(ctx, "acct-1", threads) }); n != 0 {
		t.Errorf("re-threading an unchanged account wrote %d bytes, want 0", n)
	}
}

func TestReplaceThreadsRewritesOnlyTheMessagesThatMoved(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const bodySize = 64 << 10
	dbs := openTemp(t)
	threads := seedHeavyThreads(t, dbs, 20, bodySize)
	if err := dbs.ReplaceThreads(ctx, "acct-1", threads); err != nil {
		t.Fatalf("ReplaceThreads: %v", err)
	}

	// The last message joins the first conversation; its own disappears.
	last := threads[19]
	merged := append([]Thread{}, threads[:19]...)
	merged[0].MessageIDs = []string{"m00", "m19"}
	merged[0].LastDate = last.LastDate
	n := mirrorBytesWritten(t, dbs, func() error { return dbs.ReplaceThreads(ctx, "acct-1", merged) })
	if limit := int64(2 * bodySize); n == 0 || n > limit {
		t.Errorf("moving one message wrote %d bytes, want one body's worth (at most %d)", n, limit)
	}

	stored, err := dbs.ListThreads(ctx, "acct-1")
	if err != nil {
		t.Fatalf("ListThreads: %v", err)
	}
	if len(stored) != 19 {
		t.Fatalf("threads = %d, want 19: the emptied conversation must go", len(stored))
	}
	if got := stored[0]; got.ID != "acct-1:ck:m00" || got.MessageCount != 2 || !got.LastDate.Equal(last.LastDate) {
		t.Errorf("merged thread = %+v, want acct-1:ck:m00 with 2 messages and the newer date", got)
	}
	m, err := dbs.GetMessage(ctx, "m19")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if m.ThreadID != "acct-1:ck:m00" {
		t.Errorf("m19 thread_id = %q, want acct-1:ck:m00", m.ThreadID)
	}
}

// A message that leaves every conversation (it was disabled) must lose its thread_id
// even though the conversation it was in lives on.
func TestReplaceThreadsClearsAMessageNoThreadHolds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbs := openTemp(t)
	seedThreadSet(t, dbs, "acct-1", "folder-1")
	thread := Thread{ID: "t", AccountID: "acct-1", MessageIDs: []string{"a", "b"}}
	if err := dbs.ReplaceThreads(ctx, "acct-1", []Thread{thread}); err != nil {
		t.Fatalf("ReplaceThreads: %v", err)
	}
	thread.MessageIDs = []string{"a"}
	if err := dbs.ReplaceThreads(ctx, "acct-1", []Thread{thread}); err != nil {
		t.Fatalf("ReplaceThreads: %v", err)
	}
	for id, want := range map[string]string{"a": "acct-1:t", "b": ""} {
		m, err := dbs.GetMessage(ctx, id)
		if err != nil {
			t.Fatalf("GetMessage(%s): %v", id, err)
		}
		if m.ThreadID != want {
			t.Errorf("%s thread_id = %q, want %q", id, m.ThreadID, want)
		}
	}
}

func TestRebuildPeopleWritesOnlyWhatChanged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dbs := openTemp(t)
	seedHeavyThreads(t, dbs, 20, 1<<10)
	seedPersonMessage(t, dbs, "acct-1", "folder-1", "undated", time.Time{}, Address{Address: "undated@example.test"}, nil, nil)
	if err := dbs.RebuildPeople(ctx, "acct-1"); err != nil {
		t.Fatalf("RebuildPeople: %v", err)
	}
	if n := mirrorBytesWritten(t, dbs, func() error { return dbs.RebuildPeople(ctx, "acct-1") }); n != 0 {
		t.Errorf("rebuilding unchanged people wrote %d bytes, want 0", n)
	}

	// One correspondent writes again and another's only message is hidden.
	seedPersonMessage(t, dbs, "acct-1", "folder-1", "again", threadBase.Add(time.Hour), Address{Address: "m00@example.test"}, nil, nil)
	if _, err := dbs.Mirror.Write.ExecContext(ctx, `UPDATE messages SET disabled_at = ? WHERE id = 'm01'`, formatTime(threadBase)); err != nil {
		t.Fatal(err)
	}
	if err := dbs.RebuildPeople(ctx, "acct-1"); err != nil {
		t.Fatalf("RebuildPeople: %v", err)
	}
	rows, err := dbs.ListPeople(ctx)
	if err != nil {
		t.Fatalf("ListPeople: %v", err)
	}
	byAddr := map[string]PersonRow{}
	for _, r := range rows {
		byAddr[r.Address] = r
	}
	if p := byAddr["m00@example.test"]; p.MessageCount != 2 || p.LastSubject != "Subject again" {
		t.Errorf("m00 = %+v, want 2 messages and the newest subject", p)
	}
	if _, ok := byAddr["m01@example.test"]; ok {
		t.Error("m01 is still listed after its only message was hidden")
	}
}
