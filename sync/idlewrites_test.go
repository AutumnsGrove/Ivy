package sync_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AutumnsGrove/Ivy/internal/mailworld"
	"github.com/AutumnsGrove/Ivy/store"
	ivysync "github.com/AutumnsGrove/Ivy/sync"
)

// A worker reconciles every five minutes even when the mailbox is silent, so what an
// idle pass writes is written about 290 times a day for each account. It may record
// that it ran (sync state, folder times), but its cost must not depend on how much
// mail is mirrored: it used to rewrite every stored body (N54).
func TestAnIdleFetchDoesNotRewriteTheMailbox(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w := newWorld(t)
	acc := w.Account("me@grove.test", "secret")
	dbs := newStore(t)
	seedAccountRow(t, dbs, store.Account{ID: "acct-1", Address: "me@grove.test"})
	body := strings.Repeat("A line of ordinary mail text.\r\n", 2000) // about 62 KB
	const messages = 30
	for i := range messages {
		acc.Deliver("INBOX", mailworld.Msg().From(fmt.Sprintf("s%d@example.com", i)).
			Subject(fmt.Sprintf("Letter %d", i)).Text(body).Build())
	}
	f := ivysync.NewFetcher(dbs)
	acct := accountFor(t, w, "acct-1", "me@grove.test", "secret")
	for range 2 { // mirror, then let any backlog drain
		if _, err := f.Fetch(ctx, acct); err != nil {
			t.Fatalf("Fetch: %v", err)
		}
	}

	if _, err := dbs.Mirror.Write.ExecContext(ctx, `PRAGMA wal_autocheckpoint = 0`); err != nil {
		t.Fatal(err)
	}
	var busy, logged, moved int
	if err := dbs.Mirror.Write.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logged, &moved); err != nil || busy != 0 {
		t.Fatalf("empty the WAL: busy=%d err=%v", busy, err)
	}
	res, err := f.Fetch(ctx, acct)
	if err != nil {
		t.Fatalf("idle Fetch: %v", err)
	}
	if res.Stored != 0 || res.Skipped != messages {
		t.Fatalf("idle Fetch = %+v, want nothing stored and %d skipped", res, messages)
	}
	info, err := os.Stat(filepath.Join(dbs.Dir, "mirror.db-wal"))
	if err != nil {
		t.Fatalf("stat WAL: %v", err)
	}
	t.Logf("idle pass wrote %d bytes for %d folders", info.Size(), res.Folders)
	if limit := int64(256 << 10); info.Size() > limit {
		t.Errorf("an idle pass wrote %d bytes to the mirror, want at most %d", info.Size(), limit)
	}
}
