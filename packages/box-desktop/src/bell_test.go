package main

import "testing"

// Clear all on the bell is kept with the admin's settings; a wrong value isn't.
func TestBellClearedIsKept(t *testing.T) {
	store := &Store{Folder: t.TempDir()}
	at := "2026-12-19T10:00:00Z"
	if _, err := store.Save(1, map[string]any{"notifications": map[string]any{"cleared_until": at}}); err != nil {
		t.Fatal(err)
	}
	if got := store.Load(1)["notifications"].(map[string]any)["cleared_until"]; got != at {
		t.Fatalf("got %v", got)
	}
	wrong := checkPrefs(map[string]any{"notifications": map[string]any{"cleared_until": 5.0}})
	if got := wrong["notifications"].(map[string]any)["cleared_until"]; got != "" {
		t.Fatalf("got %v", got)
	}
}
