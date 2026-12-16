package installations

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fontget/internal/paths"
	"fontget/internal/testutil"
)

func upsert(t *testing.T, id, name, scope string) {
	t.Helper()
	if err := UpsertInstallation(UpsertParams{
		FontID:      id,
		CatalogName: name,
		Scope:       scope,
		Files:       []InstalledFontFile{{Path: "/" + id + ".ttf"}},
	}); err != nil {
		t.Fatal(err)
	}
}

func catalogName(t *testing.T, reg *Registry, id string) string {
	t.Helper()
	inst := reg.FindByFontID(id)
	if inst == nil {
		return ""
	}
	return inst.CatalogName
}

func TestScopesUseSeparateFilesAndMachineWinsOnMerge(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	upsert(t, "shared.font", "User Copy", "user")
	upsert(t, "shared.font", "Machine Copy", "machine")
	upsert(t, "only.user", "U", "")

	userFile := filepath.Join(home, ".fontget", FileName)
	machineFile := filepath.Join(home, "machine", FileName)
	userData, err := os.ReadFile(userFile)
	if err != nil {
		t.Fatal(err)
	}
	machineData, err := os.ReadFile(machineFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(userData), "User Copy") || strings.Contains(string(userData), "Machine Copy") {
		t.Fatalf("user file = %s", userData)
	}
	if !strings.Contains(string(machineData), "Machine Copy") || strings.Contains(string(machineData), "User Copy") {
		t.Fatalf("machine file = %s", machineData)
	}
	if runtime.GOOS != "windows" {
		for path, want := range map[string]os.FileMode{
			userFile:                  0o600,
			machineFile:               0o644,
			machineFile + ".lock":     0o664,
			filepath.Dir(machineFile): 0o755,
		} {
			st, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if st.Mode().Perm() != want {
				t.Fatalf("%s mode = %o want %o", path, st.Mode().Perm(), want)
			}
		}
	}

	merged, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := catalogName(t, merged, "shared.font"); got != "Machine Copy" {
		t.Fatalf("merged winner = %q, want Machine Copy", got)
	}
	if catalogName(t, merged, "only.user") != "U" {
		t.Fatal("user-only record missing from merged view")
	}

	// Removing from one scope leaves the other.
	if err := RemoveInstallation("shared.font", "machine"); err != nil {
		t.Fatal(err)
	}
	merged, _ = Load()
	if got := catalogName(t, merged, "shared.font"); got != "User Copy" {
		t.Fatalf("after machine removal = %q, want User Copy", got)
	}
	if err := RemoveInstallation("shared.font", "user"); err != nil {
		t.Fatal(err)
	}
	merged, _ = Load()
	if merged.FindByFontID("shared.font") != nil {
		t.Fatal("record should be gone from both scopes")
	}
}

func TestLoadScopeIsPerScope(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	upsert(t, "u.font", "U", "user")
	upsert(t, "m.font", "M", "Machine")
	user, err := LoadScope("user")
	if err != nil {
		t.Fatal(err)
	}
	machine, err := LoadScope("machine")
	if err != nil {
		t.Fatal(err)
	}
	if user.FindByFontID("u.font") == nil || user.FindByFontID("m.font") != nil {
		t.Fatalf("user scope = %+v", user.Installations)
	}
	if machine.FindByFontID("m.font") == nil || machine.FindByFontID("u.font") != nil {
		t.Fatalf("machine scope = %+v", machine.Installations)
	}
}

func TestCorruptMachineRegistryIsAnError(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	upsert(t, "u.font", "U", "user")
	// Only a permission problem is skipped (and logged) so a normal user can still list;
	// anything else, such as corrupt JSON, surfaces.
	machineFile := filepath.Join(home, "machine", FileName)
	if err := os.MkdirAll(filepath.Dir(machineFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(machineFile, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("corrupt machine registry should be an error")
	}
}

func TestMachineWriteWithoutMachineDirReturnsError(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	blocker := filepath.Join(home, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FONTGET_MACHINE_DIR", filepath.Join(blocker, "machine"))
	err := UpsertInstallation(UpsertParams{FontID: "m.font", Scope: "machine", Files: []InstalledFontFile{{Path: "/m.ttf"}}})
	if err == nil {
		t.Fatal("machine write must fail when the machine dir cannot be created")
	}
	if _, statErr := os.Stat(filepath.Join(home, ".fontget", FileName)); statErr == nil {
		t.Fatal("machine write must not fall back to the user file")
	}
}

func writeLegacy(t *testing.T, home string) string {
	t.Helper()
	dir := filepath.Join(home, ".fontget")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, FileName)
	body := `{
		"schema_version": "1.1",
		"installations": {
			"user.font": {"font_id": "user.font", "scope": "user", "catalog_name": "User"},
			"machine.font": {"font_id": "machine.font", "scope": " Machine ", "catalog_name": "Legacy"},
			"both.font": {"font_id": "both.font", "scope": "machine", "catalog_name": "LegacyBoth"}
		}
	}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLegacyMachineRowsFallBackWhenMachineDirNotWritable(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	legacy := writeLegacy(t, home)
	// machine dir does not exist and we cannot create files in it -> readers use legacy rows
	t.Setenv("FONTGET_MACHINE_DIR", filepath.Join(home, "missing", "machine"))

	machine, err := LoadScope("machine")
	if err != nil {
		t.Fatal(err)
	}
	if catalogName(t, machine, "machine.font") != "Legacy" || machine.FindByFontID("user.font") != nil {
		t.Fatalf("machine fallback = %+v", machine.Installations)
	}
	merged, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if merged.FindByFontID("machine.font") == nil || merged.FindByFontID("user.font") == nil {
		t.Fatalf("merged = %+v", merged.Installations)
	}
	user, err := LoadScope("user")
	if err != nil {
		t.Fatal(err)
	}
	if user.FindByFontID("machine.font") != nil || user.FindByFontID("user.font") == nil {
		t.Fatalf("user scope should hold only user rows, got %+v", user.Installations)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatal(err)
	}
}

func TestCopyLegacyMachineRows(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	legacy := writeLegacy(t, home)
	before, _ := os.ReadFile(legacy)

	// An ID already in the machine registry is not overwritten.
	upsert(t, "both.font", "Existing", "machine")

	CopyLegacyMachineRows()
	CopyLegacyMachineRows() // one-time: running again changes nothing

	machine, err := LoadScope("machine")
	if err != nil {
		t.Fatal(err)
	}
	if catalogName(t, machine, "machine.font") != "Legacy" {
		t.Fatalf("machine.font not copied: %+v", machine.Installations)
	}
	if catalogName(t, machine, "both.font") != "Existing" {
		t.Fatalf("existing machine row overwritten: %q", catalogName(t, machine, "both.font"))
	}
	if machine.FindByFontID("user.font") != nil {
		t.Fatal("user rows must not be copied")
	}
	after, _ := os.ReadFile(legacy)
	if string(before) != string(after) {
		t.Fatal("legacy file must never be modified")
	}

	// After the copy a machine removal is final (the legacy row must not reappear).
	if err := RemoveInstallation("machine.font", "machine"); err != nil {
		t.Fatal(err)
	}
	merged, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if merged.FindByFontID("machine.font") != nil {
		t.Fatal("removed machine record reappeared from the legacy file")
	}
}

func TestNoUserProfile(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	cwd, _ := os.Getwd()
	work := t.TempDir()
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	err := UpsertInstallation(UpsertParams{FontID: "u.font", Scope: "user", Files: []InstalledFontFile{{Path: "/u.ttf"}}})
	if !errors.Is(err, paths.ErrNoUserProfile) {
		t.Fatalf("user write err = %v, want ErrNoUserProfile", err)
	}
	if _, err := LoadScope("user"); !errors.Is(err, paths.ErrNoUserProfile) {
		t.Fatalf("LoadScope(user) err = %v, want ErrNoUserProfile", err)
	}

	// Machine records still work, and Load serves them.
	upsert(t, "m.font", "M", "machine")
	reg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if reg.FindByFontID("m.font") == nil {
		t.Fatal("machine record missing")
	}
	if entries, _ := os.ReadDir(work); len(entries) != 0 {
		t.Fatalf("nothing may be created in the working directory, found %v", entries)
	}
}
