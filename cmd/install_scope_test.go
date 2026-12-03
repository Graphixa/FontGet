package cmd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"fontget/internal/cmdutils"
	"fontget/internal/installations"
	"fontget/internal/platform"
	"fontget/internal/repo"
	"fontget/internal/testutil"
)

// scopedFM is a font manager with a separate directory per scope.
type scopedFM struct {
	user, machine      *copyFontManager
	elevated           bool
	failMachineInstall bool
}

func newScopedFM(t *testing.T, elevated bool) *scopedFM {
	t.Helper()
	return &scopedFM{
		user:     &copyFontManager{dir: t.TempDir()},
		machine:  &copyFontManager{dir: t.TempDir()},
		elevated: elevated,
	}
}

func (m *scopedFM) pick(scope platform.InstallationScope) *copyFontManager {
	if scope == platform.MachineScope {
		return m.machine
	}
	return m.user
}

func (m *scopedFM) InstallFont(fontPath string, scope platform.InstallationScope, force bool, opts *platform.InstallFontOptions) error {
	if scope == platform.MachineScope && m.failMachineInstall {
		return errors.New("injected machine install failure")
	}
	return m.pick(scope).InstallFont(fontPath, scope, force, opts)
}
func (m *scopedFM) RemoveFont(fontName string, scope platform.InstallationScope, opts *platform.RemoveFontOptions) error {
	return m.pick(scope).RemoveFont(fontName, scope, opts)
}
func (m *scopedFM) GetFontDir(scope platform.InstallationScope) string { return m.pick(scope).dir }
func (m *scopedFM) RequiresElevation(scope platform.InstallationScope) bool {
	return scope == platform.MachineScope
}
func (m *scopedFM) IsElevated() (bool, error)                             { return m.elevated, nil }
func (m *scopedFM) GetElevationCommand() (string, []string, error)        { return "", nil, nil }
func (m *scopedFM) FlushFontCache(scope platform.InstallationScope) error { return nil }

const scopeTestFontID = "test.scopefam"

// scopeTestServer serves one font and counts downloads.
func scopeTestServer(t *testing.T) (files []repo.FontFile, hits *atomic.Int32) {
	t.Helper()
	payload := testutil.MinimalTTF("ScopeFam", "Regular")
	hits = &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "font/ttf")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)
	return []repo.FontFile{{
		Name:        "ScopeFam",
		Variant:     "Regular",
		Path:        "ScopeFam.ttf",
		DownloadURL: srv.URL + "/ScopeFam.ttf",
	}}, hits
}

func writeScopeTTF(t *testing.T, dir, name, family string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, testutil.MinimalTTF(family, "Regular"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func dirHasFile(t *testing.T, dir, name string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

func TestInstallFont_UserScopeSkipsWhenInstalledMachineWide(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	fm := newScopedFM(t, false)
	writeScopeTTF(t, fm.machine.dir, "ScopeFam.ttf", "ScopeFam")
	files, hits := scopeTestServer(t)

	res, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.UserScope, false, fm.user.dir, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != InstallStatusSkipped || res.Note != noteMachineWideSkip || res.Message != msgAlreadyMachineWide {
		t.Fatalf("expected machine-wide skip, got %+v", res)
	}
	if hits.Load() != 0 {
		t.Fatalf("skip must not download, got %d request(s)", hits.Load())
	}
	if dirHasFile(t, fm.user.dir, "ScopeFam.ttf") {
		t.Fatal("skip must not create a user-scope copy")
	}
}

func TestInstallFont_UserScopeInstallsWhenMachineHasUnrelatedFont(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	fm := newScopedFM(t, false)
	writeScopeTTF(t, fm.machine.dir, "Other-Regular.ttf", "OtherFam")
	files, _ := scopeTestServer(t)

	res, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.UserScope, false, fm.user.dir, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != InstallStatusCompleted || res.Note != "" {
		t.Fatalf("expected normal user install, got %+v", res)
	}
	if !dirHasFile(t, fm.user.dir, "ScopeFam.ttf") {
		t.Fatalf("expected user-scope file; dir has %v", listDir(t, fm.user.dir))
	}
}

func TestInstallFont_ForceUpdatesMachineCopyWhenElevated(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	fm := newScopedFM(t, true)
	writeScopeTTF(t, fm.machine.dir, "ScopeFam.ttf", "ScopeFam")
	files, hits := scopeTestServer(t)

	res, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.UserScope, true, fm.user.dir, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != InstallStatusCompleted || res.Note != noteForceMachineWide {
		t.Fatalf("expected machine-wide update, got %+v", res)
	}
	if hits.Load() == 0 {
		t.Fatal("force must download the package")
	}
	if dirHasFile(t, fm.user.dir, "ScopeFam.ttf") {
		t.Fatal("force must not create a user-scope duplicate")
	}
	reg, err := installations.Load()
	if err != nil {
		t.Fatal(err)
	}
	inst := reg.FindByFontID(scopeTestFontID)
	if inst == nil || inst.Scope != string(platform.MachineScope) {
		t.Fatalf("expected machine-scope record, got %+v", inst)
	}
}

func TestInstallFont_ForceMachineWideNeedsElevation(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	fm := newScopedFM(t, false)
	writeScopeTTF(t, fm.machine.dir, "ScopeFam.ttf", "ScopeFam")
	files, hits := scopeTestServer(t)

	res, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.UserScope, true, fm.user.dir, nil, true, nil)
	if !errors.Is(err, errMachineWideNeedsElevation) {
		t.Fatalf("expected elevation error, got %v", err)
	}
	if res == nil || res.Status != InstallStatusFailed {
		t.Fatalf("expected failed result, got %+v", res)
	}
	want := "is installed machine-wide (all users); updating it requires " + cmdutils.ElevationPrivileges(runtime.GOOS)
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error should say what is needed (%q): %v", want, err)
	}
	status := &InstallationStatus{}
	recordItemFailure(status, res, err)
	if !status.NeedsElevation {
		t.Fatal("an elevation failure should make the command print elevation help")
	}
	plain := &InstallationStatus{}
	recordItemFailure(plain, nil, errors.New("download failed"))
	if plain.NeedsElevation {
		t.Fatal("other failures must not print elevation help")
	}
	if hits.Load() != 0 || dirHasFile(t, fm.user.dir, "ScopeFam.ttf") {
		t.Fatal("nothing should be downloaded or installed")
	}
}

func TestInstallFont_MachineInstallReplacesUserCopy(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	fm := newScopedFM(t, true)
	files, _ := scopeTestServer(t)

	if _, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.UserScope, false, fm.user.dir, nil, true, nil); err != nil {
		t.Fatal(err)
	}
	if !dirHasFile(t, fm.user.dir, "ScopeFam.ttf") {
		t.Fatal("setup: expected user-scope copy")
	}

	res, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.MachineScope, false, fm.machine.dir, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != InstallStatusCompleted || !strings.Contains(res.Note, notePromotedUserCopy) {
		t.Fatalf("expected promote note, got %+v", res)
	}
	if !dirHasFile(t, fm.machine.dir, "ScopeFam.ttf") {
		t.Fatal("expected machine-scope file")
	}
	if dirHasFile(t, fm.user.dir, "ScopeFam.ttf") {
		t.Fatal("redundant user-scope copy should be removed")
	}
	reg, err := installations.Load()
	if err != nil {
		t.Fatal(err)
	}
	inst := reg.FindByFontID(scopeTestFontID)
	if inst == nil || inst.Scope != string(platform.MachineScope) || !inst.IsComplete() {
		t.Fatalf("expected complete machine-scope record, got %+v", inst)
	}
	if got := inst.BasenamesForDir(fm.machine.dir); len(got) != 1 {
		t.Fatalf("record should point at the machine copy, got %v", got)
	}
}

func TestInstallFont_FailedMachineInstallKeepsUserCopy(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	fm := newScopedFM(t, true)
	files, _ := scopeTestServer(t)

	if _, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.UserScope, false, fm.user.dir, nil, true, nil); err != nil {
		t.Fatal(err)
	}
	fm.failMachineInstall = true
	if _, err := installFont(context.Background(), files, scopeTestFontID, fm, platform.MachineScope, false, fm.machine.dir, nil, true, nil); err == nil {
		t.Fatal("expected machine install failure")
	}
	if !dirHasFile(t, fm.user.dir, "ScopeFam.ttf") {
		t.Fatal("user copy must survive a failed machine install")
	}
}

func TestResolveInstallTarget_SharedDirectoryHasNoOtherScope(t *testing.T) {
	testutil.SetHome(t, t.TempDir())
	// copyFontManager reports one directory for every scope.
	fm := &copyFontManager{dir: t.TempDir()}
	writeScopeTTF(t, fm.dir, "ScopeFam.ttf", "ScopeFam")

	got, err := resolveInstallTarget(fm, scopeTestFontID, "ScopeFam", platform.UserScope, fm.dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.skipNote != "" || got.redirected || got.scope != platform.UserScope {
		t.Fatalf("shared directory must not be treated as machine-wide: %+v", got)
	}
}
