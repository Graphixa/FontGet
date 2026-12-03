package cmdutils

import (
	"os"
	"os/exec"
	"path"
	"strings"
)

// unixSystemBinDirs are directories that are on sudo's secure_path (or its macOS
// equivalent) in practice, so a bare program name resolves there under sudo.
var unixSystemBinDirs = map[string]bool{
	"/bin":               true,
	"/sbin":              true,
	"/usr/bin":           true,
	"/usr/sbin":          true,
	"/usr/local/bin":     true,
	"/usr/local/sbin":    true,
	"/opt/homebrew/bin":  true,
	"/opt/homebrew/sbin": true,
	"/snap/bin":          true,
}

// ElevatedProgram returns how to invoke this program under sudo on macOS and Linux.
//
// The shell installer puts the binary in ~/.local/bin, which sudo's secure_path usually
// omits, so "sudo fontget ..." would fail with "command not found". When the running
// binary is not in a system directory this returns its absolute path instead of name.
func ElevatedProgram(name string) string {
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	onPath := ""
	if p, lookErr := exec.LookPath(name); lookErr == nil {
		// Only trust the PATH entry if it is the binary that is running now.
		a, errA := os.Stat(p)
		b, errB := os.Stat(exe)
		if errA == nil && errB == nil && os.SameFile(a, b) {
			onPath = p
		}
	}
	return programForSudo(name, exe, onPath)
}

// programForSudo is the pure decision behind ElevatedProgram. exe is the running binary's
// path and onPath is where name resolves on PATH (empty when it does not resolve to exe).
// Paths are treated as slash-separated because this only matters on macOS and Linux.
func programForSudo(name, exe, onPath string) string {
	exe = strings.TrimSpace(exe)
	if exe == "" || !strings.HasPrefix(exe, "/") {
		return name
	}
	if onPath != "" && unixSystemBinDirs[path.Dir(onPath)] {
		return name
	}
	if unixSystemBinDirs[path.Dir(exe)] {
		return name
	}
	return shellQuote(exe)
}

// shellQuote quotes s for a POSIX shell only when it contains characters that need it.
func shellQuote(s string) string {
	safe := true
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_/.@%+=:,-", r):
		default:
			safe = false
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
