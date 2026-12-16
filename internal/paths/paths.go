// Package paths decides who "the person" running FontGet is and where their
// data (and the shared machine data) lives.
package paths

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrNoUserProfile is returned when a personal directory is needed but this
// account has no personal home (root without sudo, Windows SYSTEM).
var ErrNoUserProfile = errors.New("no user profile for this account")

// Facts are the process facts PersonalHome decides from.
type Facts struct {
	GOOS     string
	Euid     int    // Unix only
	Home     string // os.UserHomeDir
	SudoUser string // $SUDO_USER
	SudoHome string // home directory of SudoUser, if it could be looked up
	Account  string // Windows account name (e.g. "SYSTEM")
}

// PersonalHome returns the home directory that holds personal data, or "" when
// the account has none (root without SUDO_USER, Windows SYSTEM).
func PersonalHome(f Facts) string {
	if f.GOOS == "windows" {
		if strings.EqualFold(f.Account, "SYSTEM") || strings.Contains(strings.ToLower(f.Home), "systemprofile") {
			return ""
		}
		return f.Home
	}
	if f.Euid == 0 {
		if strings.TrimSpace(f.SudoUser) == "" {
			return ""
		}
		return f.SudoHome
	}
	return f.Home
}

func currentFacts() Facts {
	f := Facts{GOOS: runtime.GOOS, Euid: os.Geteuid(), SudoUser: os.Getenv("SUDO_USER")}
	f.Home, _ = os.UserHomeDir()
	if runtime.GOOS == "windows" {
		if u, err := user.Current(); err == nil {
			f.Account = u.Username[strings.LastIndexAny(u.Username, `\/`)+1:]
		}
	} else if f.Euid == 0 && f.SudoUser != "" {
		if u, err := user.Lookup(f.SudoUser); err == nil {
			f.SudoHome = u.HomeDir
		}
	}
	return f
}

// Home returns the personal home directory, or ErrNoUserProfile.
func Home() (string, error) {
	if h := PersonalHome(currentFacts()); h != "" {
		return h, nil
	}
	return "", ErrNoUserProfile
}

// ConfigDir returns ~/.fontget (not created), or ErrNoUserProfile.
func ConfigDir() (string, error) {
	h, err := Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, ".fontget"), nil
}

// MachineDir returns the directory shared by every user of this machine.
// FONTGET_MACHINE_DIR (absolute path) overrides it; it exists for tests.
func MachineDir() string {
	if d := os.Getenv("FONTGET_MACHINE_DIR"); filepath.IsAbs(d) {
		return d
	}
	switch runtime.GOOS {
	case "windows":
		pd := os.Getenv("ProgramData")
		if pd == "" {
			pd = `C:\ProgramData`
		}
		return filepath.Join(pd, "FontGet")
	case "darwin":
		return "/Library/Application Support/FontGet"
	default:
		return "/var/lib/fontget"
	}
}

// MachineLogDir is where accounts without a personal home write logs.
func MachineLogDir() string {
	if runtime.GOOS != "windows" && !filepath.IsAbs(os.Getenv("FONTGET_MACHINE_DIR")) {
		return "/var/log/fontget"
	}
	return filepath.Join(MachineDir(), "Logs")
}

// SourcesDir returns the source catalog cache directory: ~/.fontget/sources,
// or the machine cache when there is no personal home.
func SourcesDir() string {
	if dir, err := ConfigDir(); err == nil {
		return filepath.Join(dir, "sources")
	}
	cache := "cache"
	if runtime.GOOS == "windows" {
		cache = "Cache"
	}
	return filepath.Join(MachineDir(), cache, "sources")
}
