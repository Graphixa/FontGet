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
