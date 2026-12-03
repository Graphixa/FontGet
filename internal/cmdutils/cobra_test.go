package cmdutils

import "testing"

func TestElevationPrivileges(t *testing.T) {
	cases := map[string]string{
		"windows": "administrator privileges",
		"linux":   "root privileges",
		"darwin":  "root privileges",
		"plan9":   "elevated privileges",
	}
	for goos, want := range cases {
		if got := ElevationPrivileges(goos); got != want {
			t.Errorf("ElevationPrivileges(%q) = %q, want %q", goos, got, want)
		}
	}
}

func TestProgramForSudo(t *testing.T) {
	cases := []struct {
		name   string
		exe    string
		onPath string
		want   string
	}{
		{"user-local install needs the full path", "/home/josh/.local/bin/fontget", "/home/josh/.local/bin/fontget", "/home/josh/.local/bin/fontget"},
		{"system dir keeps the bare name", "/usr/local/bin/fontget", "/usr/local/bin/fontget", "fontget"},
		{"apt style install", "/usr/bin/fontget", "", "fontget"},
		{"homebrew symlink on PATH wins over the cellar path", "/opt/homebrew/Cellar/fontget/2.2.0/bin/fontget", "/opt/homebrew/bin/fontget", "fontget"},
		{"cellar path without a PATH match is used as is", "/opt/homebrew/Cellar/fontget/2.2.0/bin/fontget", "", "/opt/homebrew/Cellar/fontget/2.2.0/bin/fontget"},
		{"path with spaces is quoted", "/Users/Jo Smith/bin/fontget", "", "'/Users/Jo Smith/bin/fontget'"},
		{"quote in path is escaped", "/home/o'neil/bin/fontget", "", `'/home/o'\''neil/bin/fontget'`},
		{"unknown executable falls back to the name", "", "", "fontget"},
		{"relative executable falls back to the name", "bin/fontget", "", "fontget"},
		{"windows style path falls back to the name", `C:\Tools\fontget.exe`, "", "fontget"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := programForSudo("fontget", tc.exe, tc.onPath); got != tc.want {
				t.Fatalf("programForSudo(exe=%q, onPath=%q) = %q, want %q", tc.exe, tc.onPath, got, tc.want)
			}
		})
	}
}
