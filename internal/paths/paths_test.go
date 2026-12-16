package paths

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestPersonalHome(t *testing.T) {
	tests := []struct {
		name string
		f    Facts
		want string
	}{
		{"normal unix user", Facts{GOOS: "linux", Euid: 1000, Home: "/home/alice"}, "/home/alice"},
		{"sudo: invoking user's home", Facts{GOOS: "linux", Euid: 0, Home: "/root", SudoUser: "alice", SudoHome: "/home/alice"}, "/home/alice"},
		{"root without SUDO_USER", Facts{GOOS: "linux", Euid: 0, Home: "/root"}, ""},
		{"sudo user that cannot be looked up", Facts{GOOS: "linux", Euid: 0, Home: "/root", SudoUser: "ghost"}, ""},
		{"macOS root without SUDO_USER", Facts{GOOS: "darwin", Euid: 0, Home: "/var/root"}, ""},
		{"windows user", Facts{GOOS: "windows", Home: `C:\Users\alice`, Account: "alice"}, `C:\Users\alice`},
		{"windows SYSTEM account", Facts{GOOS: "windows", Home: `C:\Users\alice`, Account: "SYSTEM"}, ""},
		{"windows systemprofile home", Facts{GOOS: "windows", Home: `C:\WINDOWS\system32\config\systemprofile`, Account: "svc"}, ""},
		{"no home at all", Facts{GOOS: "linux", Euid: 1000}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PersonalHome(tt.f); got != tt.want {
				t.Fatalf("PersonalHome(%+v) = %q, want %q", tt.f, got, tt.want)
			}
		})
	}
}

func TestMachineDirOverrideMustBeAbsolute(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "machine")
	t.Setenv("FONTGET_MACHINE_DIR", abs)
	if got := MachineDir(); got != abs {
		t.Fatalf("MachineDir() = %q, want %q", got, abs)
	}
	t.Setenv("FONTGET_MACHINE_DIR", "relative/dir")
	if got := MachineDir(); got == "relative/dir" || got == "" {
		t.Fatalf("relative override must be ignored, got %q", got)
	}
}

func TestNoProfileSourcesDirIsMachineCache(t *testing.T) {
	machine := filepath.Join(t.TempDir(), "machine")
	t.Setenv("FONTGET_MACHINE_DIR", machine)
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if _, err := Home(); !errors.Is(err, ErrNoUserProfile) {
		t.Fatalf("Home() err = %v, want ErrNoUserProfile", err)
	}
	if _, err := ConfigDir(); !errors.Is(err, ErrNoUserProfile) {
		t.Fatalf("ConfigDir() err = %v, want ErrNoUserProfile", err)
	}
	got := SourcesDir()
	if filepath.Dir(got) != filepath.Join(machine, "cache") && filepath.Dir(got) != filepath.Join(machine, "Cache") {
		t.Fatalf("SourcesDir() = %q, want under %s/cache", got, machine)
	}
}
