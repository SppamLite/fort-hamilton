package app

import (
	"slices"
	"strconv"
	"testing"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

func TestMergeByVariableName(t *testing.T) {
	base := secrets.Document{{Key: "EDIT"}, {Key: "DELETE"}, {Key: "REMOTE"}, {Key: "SAME"}, {Key: "GONE"}}
	local := secrets.Document{{Key: "EDIT", Value: "local"}, {Key: "REMOTE"}, {Key: "SAME", Value: "both"}, {Key: "NEW"}}
	disk := secrets.Document{{Key: "REMOTE", Value: "disk"}, {Key: "EDIT"}, {Key: "DELETE"}, {Key: "SAME", Value: "both"}, {Key: "OTHER"}}
	store := &memoryStore{rows: disk}
	e := &Editor{key: generateIdentity(t), store: store, rows: local, saved: base}
	if err := e.BeginMerge(); err != nil {
		t.Fatal(err)
	}
	want := secrets.Document{disk[0], local[0], disk[3], disk[4], local[3]}
	if _, ok := e.Conflict(); ok || !slices.Equal(e.rows, want) || !slices.Equal(e.saved, disk) || store.writes != 0 {
		t.Fatal("independent edits must merge in disk order without a write")
	}
}

func TestMergeAddAndDeleteConflicts(t *testing.T) {
	store := &memoryStore{rows: secrets.Document{{Key: "NEW", Value: "disk"}}}
	e := &Editor{key: generateIdentity(t), store: store, saved: secrets.Document{{Key: "REMOVED", Value: "before"}}, rows: secrets.Document{{Key: "REMOVED"}, {Key: "NEW"}}}
	if err := e.BeginMerge(); err != nil {
		t.Fatal(err)
	}
	if e.Save() == nil || e.Remove(0) == nil || store.writes != 0 {
		t.Fatal("allowed mutations during conflict review")
	}
	if c, ok := e.Conflict(); !ok || c.Name != "NEW" || c.LocalDeleted || c.DiskDeleted {
		t.Fatal("an empty value is not a deletion")
	}
	if err := e.ResolveConflict(false); err != nil {
		t.Fatal(err)
	}
	if c, ok := e.Conflict(); !ok || c.Name != "REMOVED" || !c.DiskDeleted || c.LocalDeleted {
		t.Fatal("expected a local edit versus a deletion on disk")
	}
	if err := e.ResolveConflict(false); err != nil || e.NeedsSave() || !slices.Equal(e.rows, store.rows) {
		t.Fatal("keeping the disk versions must leave a clean editor")
	}
}

func TestMergeKeepsPendingSync(t *testing.T) {
	rows := secrets.Document{{Key: "KEY"}}
	store := &memoryStore{rows: rows}
	e := &Editor{key: generateIdentity(t), store: store, rows: slices.Clone(rows), saved: slices.Clone(rows), syncPending: true}
	if err := e.BeginMerge(); err != nil {
		t.Fatal(err)
	}
	if !e.SyncPending() || e.Dirty() {
		t.Fatal("a merge does not sync the directory")
	}
}

func TestOversizedMergePreservesDraft(t *testing.T) {
	disk := make(secrets.Document, 4096)
	for i := range disk {
		disk[i].Key = "KEY_" + strconv.Itoa(i)
	}
	store := &memoryStore{rows: disk}
	local := secrets.Document{{Key: "LOCAL"}}
	e := &Editor{key: generateIdentity(t), store: store, rows: slices.Clone(local)}
	if err := e.BeginMerge(); err == nil || !slices.Equal(e.rows, local) || len(e.saved) != 0 || !e.Dirty() || store.writes != 0 {
		t.Fatal("oversized merge must leave the draft and original revision intact")
	}
	if err := e.Remove(0); err != nil {
		t.Fatal("failed merge left the draft locked")
	}
}
