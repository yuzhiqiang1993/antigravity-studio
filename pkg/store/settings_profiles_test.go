package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestSettingsProfileFileIsLocalAndVersioned(t *testing.T) {
	dir := t.TempDir()
	s, err := NewConfigStore(NewAppDataPaths(dir))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, settingsProfilesFile)
	empty, err := s.SettingsProfiles()
	if err != nil || len(empty.Profiles) != 0 {
		t.Fatal("initial read", err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("reading created file", err)
	}
	cfg := s.Get()
	p := model.CaptureSettingsProfile(&cfg)
	p.Lightweight = !cfg.LightweightMode
	for _, name := range []string{"", " spaced", "not\nvalid"} {
		if err = s.UpdateSettingsProfile(empty.Revision, name, &p); !errors.Is(err, model.ErrProfileName) {
			t.Fatal(err)
		}
	}
	if err = s.UpdateSettingsProfile(empty.Revision, "Office", &p); err != nil {
		t.Fatal(err)
	}
	if err = s.UpdateSettingsProfile(empty.Revision, "Home", &p); !errors.Is(err, model.ErrProfileConflict) {
		t.Fatal("stale write", err)
	}
	book, err := s.SettingsProfiles()
	if err != nil || book.Profiles["Office"].Lightweight != p.Lightweight {
		t.Fatal("restore", err)
	}
	if err = s.UpdateSettingsProfile(book.Revision, "OFFICE", &p); !errors.Is(err, model.ErrProfileName) {
		t.Fatal("duplicate accepted", err)
	}
	done := make(chan error, 2)
	for _, name := range []string{"Home", "Travel"} {
		go func() { done <- s.UpdateSettingsProfile(book.Revision, name, &p) }()
	}
	first, second := <-done, <-done
	if (first != nil || !errors.Is(second, model.ErrProfileConflict)) && (second != nil || !errors.Is(first, model.ErrProfileConflict)) {
		t.Fatal("competing writes", first, second)
	}
	if err = s.UpdateSettingsProfile(book.Revision, "Office", nil); !errors.Is(err, model.ErrProfileConflict) {
		t.Fatal("stale delete", err)
	}
	book, err = s.SettingsProfiles()
	if err != nil || len(book.Profiles) != 2 {
		t.Fatal(err)
	}
	if err = s.UpdateSettingsProfile(book.Revision, "Office", nil); err != nil {
		t.Fatal(err)
	}
	if current := s.Get(); current.ConfigRevision != cfg.ConfigRevision || current.LightweightMode != cfg.LightweightMode {
		t.Fatal("edited live settings")
	}
	for _, bad := range []string{`{"profiles":{},"future":true}`, `{"profiles":{"Office":{}}}`, `{}`, `{}` + `{}`, `{"profiles":`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateSettingsProfile(book.Revision, "Office", &p); !errors.Is(err, model.ErrProfileInvalid) {
			t.Fatal("invalid data accepted", err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != bad {
			t.Fatal("damaged file was overwritten", err)
		}
	}
}
