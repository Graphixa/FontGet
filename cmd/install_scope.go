package cmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"fontget/internal/cmdutils"
	"fontget/internal/installations"
	"fontget/internal/output"
	"fontget/internal/platform"
	"fontget/internal/repo"
	"fontget/internal/shared"
)

// A font that is already installed machine-wide is visible to every account, so a
// user-scope copy adds nothing but a duplicate registration (and, because the install
// registry holds one record per Font ID, it would overwrite the machine-scope record).
// These helpers keep a Font ID in a single scope:
//
//   - user-scope install, font already machine-wide: skip, or with --force update the
//     machine-wide copy (requires elevation)
//   - machine-scope install, FontGet-managed user-scope copy exists: after the machine
//     install succeeds, remove the now-redundant user-scope copy ("promote")

const (
	noteMachineWideSkip     = "already installed machine-wide (all users)"
	noteForceMachineWide    = "updated machine-wide"
	notePromotedUserCopy    = "replaced user-scope copy"
	notePromoteUserCopyFail = "user-scope copy not removed"
	msgAlreadyMachineWide   = "Already installed machine-wide (all users)"
)

// errMachineWideNeedsElevation is returned when --force would update a machine-wide
// font from a session that cannot write to the machine font directory. Callers prefix it
// with the font name ("Roboto is installed machine-wide (all users); ...") and print the
// platform's elevation help once per run.
var errMachineWideNeedsElevation = errors.New("installed machine-wide (all users); updating it requires " + cmdutils.ElevationPrivileges(runtime.GOOS))

// userCopy is a FontGet-managed user-scope install that a machine-scope install replaces.
type userCopy struct {
	dir       string
	basenames []string
}

// installTarget is where installFont actually installs a font.
type installTarget struct {
	scope   platform.InstallationScope
	fontDir string
	// skipNote is set when nothing should be installed because the font is already
	// available machine-wide.
	skipNote string
	// redirected is true when --force turned a user-scope request into a machine-scope update.
	redirected bool
	// replaces is the user-scope copy to remove once a machine-scope install succeeds.
	replaces *userCopy
}

// resolveInstallTarget decides where a font should be installed given the requested scope.
// It fails open: any lookup problem leaves the requested scope untouched.
func resolveInstallTarget(fm platform.FontManager, fontID, fontName string, scope platform.InstallationScope, fontDir string, force bool) (installTarget, error) {
	t := installTarget{scope: scope, fontDir: fontDir}
	if fm == nil || strings.TrimSpace(fontID) == "" {
		return t, nil
	}

	switch scope {
	case platform.MachineScope:
		t.replaces = findUserCopyToReplace(fm, fontID, fontDir)
	case platform.UserScope:
		machineDir := fm.GetFontDir(platform.MachineScope)
		if sameFontDir(machineDir, fontDir) {
			return t, nil // scopes share a directory; there is no other scope to check
		}
		if !installedInMachineScope(fm, fontID, fontName, machineDir) {
			return t, nil
		}
		// A copy that already exists in the user scope keeps its existing behavior.
		if ok, _ := checkFontsAlreadyInstalled(fontID, fontName, platform.UserScope, fm); ok {
			return t, nil
		}
		if !force {
			t.skipNote = noteMachineWideSkip
			return t, nil
		}
		if fm.RequiresElevation(platform.MachineScope) {
			elevated, err := fm.IsElevated()
			if err != nil {
				return t, fmt.Errorf("failed to check elevation status: %w", err)
			}
			if !elevated {
				return t, errMachineWideNeedsElevation
			}
		}
		t.scope = platform.MachineScope
		t.fontDir = machineDir
		t.redirected = true
	}
	return t, nil
}

// sameFontDir reports whether two font directories are the same path.
func sameFontDir(a, b string) bool {
	ka, kb := installations.NormalizePathKey(a), installations.NormalizePathKey(b)
	return ka != "" && ka == kb
}

// installedInMachineScope reports whether fontID looks installed in the machine scope.
//
// It trusts the install registry when it has a record for the font, and otherwise runs a
// scan that only parses files whose names resemble the font, so a large machine font
// directory (for example C:\Windows\Fonts) is never fully parsed on every install.
// This also finds fonts installed by another account or by other tools.
func installedInMachineScope(fm platform.FontManager, fontID, fontName, machineDir string) bool {
	if ok, handled := checkInstalledViaRegistry(fontID, platform.MachineScope); handled {
		return ok
	}
	name := repo.FontKey(fontName)
	if name == "" || strings.TrimSpace(machineDir) == "" {
		return false
	}
	names, err := platform.ListInstalledFonts(machineDir)
	if err != nil {
		output.GetDebug().State("Machine-scope check skipped for %s: %v", fontID, err)
		return false
	}
	var refs []installedFontRef
	for _, n := range names {
		if strings.Contains(repo.FontKey(n), name) {
			refs = append(refs, installedFontRef{fontPath: filepath.Join(machineDir, n), fileName: n, scope: platform.MachineScope})
		}
	}
	if len(refs) == 0 {
		return false
	}

	families := groupByFamily(parseInstalledFontRefs(refs))
	var familyNames []string
	for family := range families {
		if repo.FontKey(family) == name {
			return true
		}
		familyNames = append(familyNames, family)
	}
	matches, err := repo.MatchAllInstalledFonts(familyNames, shared.IsCriticalSystemFont)
	if err != nil {
		return false
	}
	for _, m := range matches {
		if m != nil && strings.EqualFold(m.FontID, fontID) {
			return true
		}
	}
	return false
}

// findUserCopyToReplace returns the FontGet-managed user-scope copy of fontID, if the
// registry records one. It must be called before the machine install, because tracking
// the machine install overwrites the single per-Font-ID registry record.
func findUserCopyToReplace(fm platform.FontManager, fontID, machineDir string) *userCopy {
	userDir := fm.GetFontDir(platform.UserScope)
	if sameFontDir(userDir, machineDir) {
		return nil
	}
	reg, err := installations.Load()
	if err != nil {
		return nil
	}
	inst := reg.FindByFontID(fontID)
	if inst == nil || !inst.IsComplete() || !strings.EqualFold(strings.TrimSpace(inst.Scope), string(platform.UserScope)) {
		return nil
	}
	basenames := inst.BasenamesForDir(userDir)
	if len(basenames) == 0 {
		return nil
	}
	return &userCopy{dir: userDir, basenames: basenames}
}

// removeUserCopy deletes a replaced user-scope copy. It deliberately passes no Font ID so
// removeFontFiles leaves the registry alone: the record now describes the machine install.
func removeUserCopy(ctx context.Context, fm platform.FontManager, c *userCopy) error {
	if c == nil || len(c.basenames) == 0 {
		return nil
	}
	unlock, err := installations.LockDestination(ctx, c.dir)
	if err != nil {
		return err
	}
	defer unlock()
	_, _, failed, _, errs, remErr := removeFontFiles(RemoveFontFilesParams{
		Ctx:                  ctx,
		MatchingFonts:        c.basenames,
		FontManager:          fm,
		Scope:                platform.UserScope,
		FontDir:              c.dir,
		IsCriticalSystemFont: shared.IsCriticalSystemFont,
	})
	if remErr != nil {
		return remErr
	}
	if failed > 0 {
		return fmt.Errorf("could not remove %d user-scope file(s): %s", failed, strings.Join(errs, "; "))
	}
	return nil
}
