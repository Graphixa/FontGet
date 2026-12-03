package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fontget/internal/installations"
	"fontget/internal/platform"
	"fontget/internal/testutil"
)

func registryWithRecord(t *testing.T, fontID string, scope platform.InstallationScope) *installations.Registry {
	t.Helper()
	testutil.SetHome(t, t.TempDir())
	dir := t.TempDir()
	p := filepath.Join(dir, "Rec.ttf")
	if err := os.WriteFile(p, testutil.MinimalTTF("RecFam", "Regular"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := installations.UpsertInstallation(installations.UpsertParams{
		FontID: fontID,
		Scope:  string(scope),
		Files:  []installations.InstalledFontFile{{Path: p}},
	})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := installations.Load()
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestTrackingFontIDForScope(t *testing.T) {
	reg := registryWithRecord(t, "test.rec", platform.MachineScope)

	cases := []struct {
		name   string
		fontID string
		reg    *installations.Registry
		scope  platform.InstallationScope
		want   string
	}{
		{"record matches removal scope", "test.rec", reg, platform.MachineScope, "test.rec"},
		{"record describes the other scope", "test.rec", reg, platform.UserScope, ""},
		{"no record for the font", "test.other", reg, platform.UserScope, "test.other"},
		{"no registry loaded", "test.rec", nil, platform.UserScope, "test.rec"},
		{"empty font id stays empty", "", reg, platform.UserScope, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := trackingFontIDForScope(tc.fontID, tc.reg, tc.scope); got != tc.want {
				t.Fatalf("trackingFontIDForScope(%q, %v) = %q, want %q", tc.fontID, tc.scope, got, tc.want)
			}
		})
	}
}

func TestMachineWideRemovalHint(t *testing.T) {
	cases := []struct {
		goos     string
		want     string
		mustNot  string
		wantFull string
	}{
		{"windows", "as administrator", "sudo", "still installed machine-wide (all users)"},
		{"linux", "'sudo fontget remove <font>'", "administrator", "still installed machine-wide (all users)"},
		{"darwin", "'sudo fontget remove <font>'", "administrator", "still installed machine-wide (all users)"},
	}
	for _, tc := range cases {
		t.Run(tc.goos, func(t *testing.T) {
			got := machineWideRemovalHint(tc.goos, "fontget")
			if !strings.Contains(got, tc.want) || strings.Contains(got, tc.mustNot) || !strings.Contains(got, tc.wantFull) {
				t.Fatalf("machineWideRemovalHint(%q) = %q", tc.goos, got)
			}
		})
	}
}

func TestMachineWideRemovalHint_UsesGivenProgram(t *testing.T) {
	got := machineWideRemovalHint("linux", "/home/josh/.local/bin/fontget")
	if !strings.Contains(got, "'sudo /home/josh/.local/bin/fontget remove <font>'") {
		t.Fatalf("hint should use the full program path: %q", got)
	}
}

func TestOppositeScopeRemovalHint(t *testing.T) {
	t.Run("not elevated names the privilege needed", func(t *testing.T) {
		got := oppositeScopeRemovalHint("machine", newScopedFM(t, false))
		if !strings.Contains(got, "still installed machine-wide (all users)") {
			t.Fatalf("hint should say the font is still installed machine-wide: %q", got)
		}
	})
	t.Run("elevated keeps the plain scope hint", func(t *testing.T) {
		got := oppositeScopeRemovalHint("machine", newScopedFM(t, true))
		if strings.Contains(got, "administrator") || !strings.Contains(got, "--scope machine") {
			t.Fatalf("elevated hint should only name the flag: %q", got)
		}
	})
	t.Run("user scope hint never mentions administrator", func(t *testing.T) {
		got := oppositeScopeRemovalHint("user", newScopedFM(t, false))
		if strings.Contains(got, "administrator") || !strings.Contains(got, "--scope user") {
			t.Fatalf("user hint should only name the flag: %q", got)
		}
	})
	t.Run("nil manager falls back to the plain hint", func(t *testing.T) {
		if got := oppositeScopeRemovalHint("machine", nil); !strings.Contains(got, "--scope machine") {
			t.Fatalf("unexpected hint: %q", got)
		}
	})
}
