package testutil

import (
	"path/filepath"
	"testing"
)

// SetHome points the person's home and every machine-wide location at home so tests
// never touch real directories: HOME/USERPROFILE (os.UserHomeDir on Unix and Windows),
// LOCALAPPDATA, ProgramData, FONTGET_MACHINE_DIR (home/machine) and no SUDO_USER.
func SetHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	t.Setenv("ProgramData", filepath.Join(home, "ProgramData"))
	t.Setenv("FONTGET_MACHINE_DIR", filepath.Join(home, "machine"))
	t.Setenv("SUDO_USER", "")
}
