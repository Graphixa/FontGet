package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fontget/internal/paths"
	"fontget/internal/testutil"
)

// personalManifest writes a personal manifest holding the built-in sources plus extra.
func personalManifest(t *testing.T, extra map[string]SourceConfig) {
	t.Helper()
	m, err := createDefaultManifest()
	if err != nil {
		t.Fatal(err)
	}
	for n, s := range extra {
		m.Sources[n] = s
	}
	if err := SaveManifest(m); err != nil {
		t.Fatal(err)
	}
}

func TestLoadManifestMergesSharedAndPersonal(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	personalManifest(t, map[string]SourceConfig{
		"Mine":      {URL: "https://example.com/mine.json", Prefix: "mine", Enabled: true, Filename: "mine.json", Priority: 100},
		"Clash":     {URL: "https://example.com/c1.json", Prefix: "corp", Enabled: true, Filename: "clash.json", Priority: 101},
		"Other Pfx": {URL: "https://example.com/o.json", Prefix: "teamx", Enabled: true, Filename: "o.json", Priority: 102},
	})
	if err := SaveSharedSources(map[string]SourceConfig{
		"Corp":     {URL: "https://example.com/corp.json", Prefix: "corp", Enabled: true, Filename: "corp.json", Priority: 50},
		"Team X":   {URL: "https://example.com/t.json", Prefix: "teamx", Enabled: true, Filename: "t.json", Priority: 51},
		"Built-in": {URL: "https://example.com/b.json", Prefix: "google", Enabled: true, Filename: "b.json", Priority: 52},
	}); err != nil {
		t.Fatal(err)
	}

	m, err := LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Sources["Google Fonts"]; !ok {
		t.Fatal("built-in source missing")
	}
	for name, want := range map[string]string{"Corp": "shared", "Team X": "shared", "Mine": "personal", "Google Fonts": "built-in"} {
		s, ok := m.Sources[name]
		if !ok {
			t.Fatalf("%s missing from merged view", name)
		}
		if got := SourceOrigin(name, s); got != want {
			t.Fatalf("origin(%s) = %s want %s", name, got, want)
		}
	}
	// Shared wins over personal sources with the same prefix; the personal ones are skipped.
	for _, name := range []string{"Clash", "Other Pfx"} {
		if _, ok := m.Sources[name]; ok {
			t.Fatalf("personal %q should be skipped by the shared source", name)
		}
	}
	// A shared source cannot take a built-in's prefix.
	if _, ok := m.Sources["Built-in"]; ok {
		t.Fatal("shared source clashing with a built-in must be ignored")
	}

	// Saving the merged view keeps shared sources out of the personal file and keeps
	// the skipped personal sources.
	if err := SaveManifest(m); err != nil {
		t.Fatal(err)
	}
	dir, _ := GetAppConfigDir()
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk Manifest
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Corp", "Team X"} {
		if _, ok := onDisk.Sources[name]; ok {
			t.Fatalf("shared source %q leaked into the personal manifest", name)
		}
	}
	for _, name := range []string{"Mine", "Clash", "Other Pfx"} {
		if _, ok := onDisk.Sources[name]; !ok {
			t.Fatalf("personal source %q lost on save", name)
		}
	}
}

func TestSourceClashMessage(t *testing.T) {
	m := &Manifest{Sources: map[string]SourceConfig{
		"Google Fonts": {Prefix: "google"},
		"Corp":         {Prefix: "corp", Shared: true},
		"Mine":         {Prefix: "mine"},
	}}
	tests := []struct{ name, prefix, want string }{
		{"New", "corp", `prefix "corp" is already used by a shared source`},
		{"New", "MINE", `prefix "MINE" is already used by a personal source`},
		{"google fonts", "x", `name "google fonts" is already used by a built-in source`},
		{"Mine", "other", `name "Mine" is already used by a personal source`},
		{"New", "new", ""},
	}
	for _, tt := range tests {
		if got := SourceClash(m, tt.name, tt.prefix); got != tt.want {
			t.Errorf("SourceClash(%q,%q) = %q, want %q", tt.name, tt.prefix, got, tt.want)
		}
	}
}

func TestSharedSourcesFileHoldsOnlySourceFields(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	if err := SaveSharedSources(map[string]SourceConfig{
		"Corp": {URL: "https://example.com/corp.json", Prefix: "corp", Enabled: true, Filename: "corp.json", Priority: 50, FontCount: 7, Version: "9", Shared: true},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(paths.MachineDir(), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"font_count", "version", "last_synced", "Shared"} {
		if strings.Contains(string(data), field) {
			t.Fatalf("shared file should not contain %q: %s", field, data)
		}
	}
	got, err := LoadSharedSources()
	if err != nil || got["Corp"].Prefix != "corp" {
		t.Fatalf("LoadSharedSources() = %+v, %v", got, err)
	}
}

func TestSaveSharedSourcesFailsWhenMachineDirNotWritable(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	blocker := filepath.Join(home, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FONTGET_MACHINE_DIR", filepath.Join(blocker, "machine"))
	err := SaveSharedSources(map[string]SourceConfig{"Corp": {Prefix: "corp"}})
	if err == nil || !strings.Contains(err.Error(), "administrator rights required") {
		t.Fatalf("err = %v, want a clear permission message", err)
	}
}

func TestNoUserProfile(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	work := t.TempDir()
	cwd, _ := os.Getwd()
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	if _, err := GetAppConfigDir(); !errors.Is(err, paths.ErrNoUserProfile) {
		t.Fatalf("GetAppConfigDir err = %v, want ErrNoUserProfile", err)
	}
	if _, err := GetConfigDir(); !errors.Is(err, paths.ErrNoUserProfile) {
		t.Fatalf("GetConfigDir err = %v, want ErrNoUserProfile", err)
	}
	if cfg := GetUserPreferences(); cfg == nil || cfg.Theme.Name == "" {
		t.Fatalf("GetUserPreferences() should return defaults, got %+v", cfg)
	}
	if err := SaveUserPreferences(DefaultUserPreferences()); !errors.Is(err, paths.ErrNoUserProfile) {
		t.Fatalf("SaveUserPreferences err = %v, want ErrNoUserProfile", err)
	}
	if first, err := IsFirstRun(); err != nil || first {
		t.Fatalf("IsFirstRun() = %v, %v; want false, nil (nothing to onboard)", first, err)
	}
	m, err := LoadManifest()
	if err != nil {
		t.Fatalf("LoadManifest() = %v", err)
	}
	if _, ok := m.Sources["Google Fonts"]; !ok {
		t.Fatal("built-in sources should be served without a personal manifest")
	}
	if err := SaveManifest(m); !errors.Is(err, paths.ErrNoUserProfile) {
		t.Fatalf("SaveManifest err = %v, want ErrNoUserProfile", err)
	}
	if entries, _ := os.ReadDir(work); len(entries) != 0 {
		t.Fatalf("nothing may be created in the working directory, found %v", entries)
	}
}
