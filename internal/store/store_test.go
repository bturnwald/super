package store

import "testing"

// TestAsyncConfigFlushOnClose exercises the async batched write path for
// point values and priority-array overrides: queue several writes/deletes
// (including a last-write-wins overwrite and a write immediately undone by
// a delete, both before any background flush has run), force a flush via
// Close, reopen, and assert only the final state for each key persisted.
func TestAsyncConfigFlushOnClose(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if err := s.SaveOverride("/net/x/dev/pt1", 8, 42.5); err != nil {
		t.Fatalf("SaveOverride: %v", err)
	}
	if err := s.SaveOverride("/net/x/dev/pt1", 8, 43.0); err != nil {
		t.Fatalf("SaveOverride: %v", err)
	}
	if err := s.SaveOverride("/net/x/dev/pt2", 3, true); err != nil {
		t.Fatalf("SaveOverride: %v", err)
	}
	if err := s.DeleteOverride("/net/x/dev/pt2", 3); err != nil {
		t.Fatalf("DeleteOverride: %v", err)
	}
	if err := s.SavePointValue("/net/x/dev/pt1", 99.9); err != nil {
		t.Fatalf("SavePointValue: %v", err)
	}
	if err := s.SavePointValue("/net/x/dev/pt3", "stale"); err != nil {
		t.Fatalf("SavePointValue: %v", err)
	}
	if err := s.DeletePointValue("/net/x/dev/pt3"); err != nil {
		t.Fatalf("DeletePointValue: %v", err)
	}

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()

	overrides, err := s2.LoadOverrides()
	if err != nil {
		t.Fatalf("LoadOverrides: %v", err)
	}
	got, ok := overrides["/net/x/dev/pt1"][8]
	if !ok {
		t.Fatalf("expected override for pt1@8 to persist")
	}
	if v, ok := got.(float64); !ok || v != 43.0 {
		t.Fatalf("expected last-write-wins value 43.0, got %v", got)
	}
	if _, ok := overrides["/net/x/dev/pt2"]; ok {
		t.Fatalf("expected pt2 override to be deleted, not persisted")
	}

	values, err := s2.LoadPointValues()
	if err != nil {
		t.Fatalf("LoadPointValues: %v", err)
	}
	v, ok := values["/net/x/dev/pt1"]
	if !ok {
		t.Fatalf("expected pt1 value to persist")
	}
	if fv, ok := v.(float64); !ok || fv != 99.9 {
		t.Fatalf("expected pt1 value 99.9, got %v", v)
	}
	if _, ok := values["/net/x/dev/pt3"]; ok {
		t.Fatalf("expected pt3 value to be deleted, not persisted")
	}
}

// TestSheetFoldersRoundTrip exercises sheet folder CRUD and confirms a
// sheet's folder_id round-trips alongside it across a Close/reopen cycle.
func TestSheetFoldersRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if err := s.SaveSheetFolder("f1", "HVAC", ""); err != nil {
		t.Fatalf("SaveSheetFolder: %v", err)
	}
	if err := s.SaveSheetFolder("f2", "AHU-1", "f1"); err != nil {
		t.Fatalf("SaveSheetFolder: %v", err)
	}
	if err := s.SaveSheet("sheet-1", "Zone Logic", "f2", `{"id":"sheet-1"}`); err != nil {
		t.Fatalf("SaveSheet: %v", err)
	}
	if err := s.SaveSheet("sheet-2", "Root Logic", "", `{"id":"sheet-2"}`); err != nil {
		t.Fatalf("SaveSheet: %v", err)
	}

	if err := s.DeleteSheetFolder("f2"); err != nil {
		t.Fatalf("DeleteSheetFolder: %v", err)
	}

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()

	folders, err := s2.LoadSheetFolders()
	if err != nil {
		t.Fatalf("LoadSheetFolders: %v", err)
	}
	if len(folders) != 1 || folders[0].ID != "f1" {
		t.Fatalf("expected only f1 to remain after DeleteSheetFolder(f2), got %+v", folders)
	}

	sheets, err := s2.LoadSheets()
	if err != nil {
		t.Fatalf("LoadSheets: %v", err)
	}
	byID := make(map[string]SheetRow, len(sheets))
	for _, row := range sheets {
		byID[row.ID] = row
	}
	if byID["sheet-1"].FolderID != "f2" {
		t.Fatalf("expected sheet-1 folder_id to persist as f2 (folder deletion doesn't itself reparent/delete sheets — that's the API handler's job), got %q", byID["sheet-1"].FolderID)
	}
	if byID["sheet-2"].FolderID != "" {
		t.Fatalf("expected sheet-2 folder_id to persist as root (\"\"), got %q", byID["sheet-2"].FolderID)
	}
}
