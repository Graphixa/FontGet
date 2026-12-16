// Package installations persists FontGet install provenance for list/remove matching.
package installations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"fontget/internal/logging"
	"fontget/internal/network"
	"fontget/internal/paths"
)

// FileName is the install registry basename, in ~/.fontget (user scope) and the machine
// directory (machine scope).
const FileName = "installation_registry.json"

var mu sync.Mutex

// Registry is the on-disk installation registry root object.
type Registry struct {
	SchemaVersion string                   `json:"schema_version"`
	Created       time.Time                `json:"created"`
	LastUpdated   time.Time                `json:"last_updated"`
	Installations map[string]*Installation `json:"installations"`
}

// SFNTSnapshot is name-table data captured at install time for one file (matches list semantics).
type SFNTSnapshot struct {
	Family   string `json:"family,omitempty"`    // typographic family when present, else Name ID 1 family
	Style    string `json:"style,omitempty"`     // typographic style when present, else Name ID 2 subfamily
	FullName string `json:"full_name,omitempty"` // Name ID 4 when available
}

// InstalledFontFile is the flat row shape used at record time and inside cmd/list merge logic.
// On disk, rows are grouped under FamilyGroup for readability (large archive installs).
type InstalledFontFile struct {
	Path           string       `json:"path"`
	CatalogVariant string       `json:"catalog_variant,omitempty"` // variant label from FontGet-Sources for this archive member
	SFNT           SFNTSnapshot `json:"sfnt,omitempty"`
}

// FamilyGroup is one preferred SFNT family string and its installed files (paths on disk).
type FamilyGroup struct {
	Family string          `json:"family"`
	Files  []InstalledFace `json:"files"`
}

// InstalledFace is one installed file under a family group; family string lives on the parent group only.
type InstalledFace struct {
	Path           string `json:"path"`
	Style          string `json:"style,omitempty"`
	FullName       string `json:"full_name,omitempty"`
	CatalogVariant string `json:"catalog_variant,omitempty"`
}

// Installation status values for interrupted or failed multi-file operations.
// Empty Status means a completed installation (Remaining must also be empty).
const (
	StatusIncompleteInstall = "incomplete_install"
	StatusIncompleteRemove  = "incomplete_remove"
)

// Installation is one catalog install record (map key: lowercase Font ID).
type Installation struct {
	FontID             string        `json:"font_id"`
	CatalogName        string        `json:"catalog_name,omitempty"`
	InstallationSource string        `json:"installation_source,omitempty"` // manifest Sources map key
	Scope              string        `json:"scope"`
	InstalledAt        time.Time     `json:"installed_at"`
	FontGetVersion     string        `json:"fontget_version,omitempty"`
	Families           []FamilyGroup `json:"families"`
	// Status is empty when complete; otherwise incomplete_install or incomplete_remove.
	Status string `json:"status,omitempty"`
	// Remaining are basenames still to install (incomplete_install) or remove (incomplete_remove).
	Remaining []string `json:"remaining,omitempty"`
	// LastErrors records unresolved file/registration/tracking issues from the last attempt.
	LastErrors []string `json:"last_errors,omitempty"`
}

// Bump when the persisted JSON contract changes incompatibly.
const schemaVersion = "1.1"

func normalizeFamilyGroups(in []FamilyGroup) []FamilyGroup {
	if len(in) == 0 {
		return nil
	}
	out := make([]FamilyGroup, 0, len(in))
	for _, g := range in {
		fam := strings.TrimSpace(g.Family)
		var faces []InstalledFace
		seen := make(map[string]struct{})
		for _, fc := range g.Files {
			p := strings.TrimSpace(fc.Path)
			if p == "" {
				continue
			}
			p = filepath.Clean(p)
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			faces = append(faces, InstalledFace{
				Path:           p,
				Style:          strings.TrimSpace(fc.Style),
				FullName:       strings.TrimSpace(fc.FullName),
				CatalogVariant: strings.TrimSpace(fc.CatalogVariant),
			})
		}
		if len(faces) == 0 {
			continue
		}
		sortFaces(faces)
		out = append(out, FamilyGroup{Family: fam, Files: faces})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Family) < strings.ToLower(out[j].Family)
	})
	return out
}

func sortFaces(faces []InstalledFace) {
	sort.Slice(faces, func(i, j int) bool {
		si, sj := styleSortKey(faces[i].Style), styleSortKey(faces[j].Style)
		if si != sj {
			return si < sj
		}
		return faces[i].Path < faces[j].Path
	})
}

func styleSortKey(style string) int {
	switch strings.TrimSpace(style) {
	case "Regular":
		return 0
	case "Italic":
		return 1
	case "Bold":
		return 2
	case "Bold Italic":
		return 3
	default:
		return 100
	}
}

func isMachineScope(scope string) bool {
	return strings.EqualFold(strings.TrimSpace(scope), "machine")
}

func newEmptyRegistry() *Registry {
	now := time.Now().UTC()
	return &Registry{
		SchemaVersion: schemaVersion,
		Created:       now,
		LastUpdated:   now,
		Installations: make(map[string]*Installation),
	}
}

// scopePath returns the registry file for a scope: the machine file for "machine",
// otherwise the personal file (paths.ErrNoUserProfile when the account has none).
func scopePath(scope string) (string, error) {
	if isMachineScope(scope) {
		return filepath.Join(paths.MachineDir(), FileName), nil
	}
	dir, err := paths.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FileName), nil
}

// lockedScope runs fn on a scope's registry file while holding the in-process mutex and
// that file's own lock. When reading the machine file (read=true) a lock that cannot be
// created or opened (a normal user has no write access there) is skipped; a lock timeout
// or cancelled context is still an error.
func lockedScope(scope string, read bool, fn func(path string, machine bool) error) error {
	path, err := scopePath(scope)
	if err != nil {
		return err
	}
	machine := isMachineScope(scope)
	fileMode, dirMode := os.FileMode(0o600), os.FileMode(0o750)
	if machine {
		fileMode, dirMode = 0o664, 0o755
	}
	unlock, err := lockFile(context.Background(), path+".lock", fileMode, dirMode)
	switch {
	case err == nil:
		defer unlock()
	case read && machine && errors.Is(err, network.ErrLocalFailure):
	default:
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	return fn(path, machine)
}

// readFile parses one registry file. A missing file is an empty registry.
func readFile(path string, machine bool) (*Registry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return newEmptyRegistry(), nil
		}
		return nil, fmt.Errorf("read installation registry: %w", err)
	}
	var reg Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("parse installation registry %q: %w", path, err)
	}
	if reg.Installations == nil {
		reg.Installations = make(map[string]*Installation)
	}
	migrated, err := applyRegistryMigrations(&reg)
	if err != nil {
		return nil, err
	}
	for _, inst := range reg.Installations {
		normalizeLoadedInstallation(inst)
	}
	if migrated {
		if err := writeFile(path, &reg, machine); err != nil && !machine {
			return nil, fmt.Errorf("persist migrated installation registry: %w", err)
		}
	}
	return &reg, nil
}

// writeFile writes a registry atomically (user: dir 0750/file 0600; machine: dir 0755/file 0644).
func writeFile(path string, reg *Registry, machine bool) error {
	reg.LastUpdated = time.Now().UTC()
	if reg.Created.IsZero() {
		reg.Created = reg.LastUpdated
	}
	reg.SchemaVersion = schemaVersion
	dirMode, fileMode := os.FileMode(0o750), os.FileMode(0o600)
	if machine {
		dirMode, fileMode = 0o755, 0o644
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return fmt.Errorf("mkdir for installation registry: %w", err)
	}
	payload, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal installation registry: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, payload, fileMode); err != nil {
		return fmt.Errorf("write installation registry temp: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		if remErr := os.Remove(tmp); remErr != nil && !os.IsNotExist(remErr) {
			return fmt.Errorf("rename installation registry: %w (temp file cleanup: %v)", err, remErr)
		}
		return fmt.Errorf("rename installation registry: %w", err)
	}
	if machine {
		_ = os.Chmod(path, fileMode)
	}
	return nil
}

// LoadScope reads one scope's registry. A missing file yields an empty registry.
// Invalid JSON returns an error (caller should not overwrite without user intent).
// The user scope needs a personal home (paths.ErrNoUserProfile otherwise); machine-scope
// rows left in a legacy personal registry are not part of the user scope.
func LoadScope(scope string) (*Registry, error) {
	path, err := scopePath(scope)
	if err != nil {
		return nil, err
	}
	reg := newEmptyRegistry()
	// An absent machine file is simply empty: do not lock (which would create the directory).
	if _, statErr := os.Stat(path); !isMachineScope(scope) || !os.IsNotExist(statErr) {
		err = lockedScope(scope, true, func(path string, machine bool) error {
			var rerr error
			reg, rerr = readFile(path, machine)
			return rerr
		})
		if err != nil {
			return nil, err
		}
	}
	if !isMachineScope(scope) {
		for k, inst := range reg.Installations {
			if inst != nil && isMachineScope(inst.Scope) {
				delete(reg.Installations, k)
			}
		}
		return reg, nil
	}
	// Without write access to the machine registry nobody can have copied the legacy rows
	// into it, so read them from the legacy personal files for IDs the machine file lacks.
	if !machineWritable() {
		for k, inst := range legacyMachineRows() {
			if _, ok := reg.Installations[k]; !ok {
				reg.Installations[k] = inst
			}
		}
	}
	return reg, nil
}

// Load reads the user and machine registries merged; the machine record wins when a
// font ID is in both. A machine registry this account cannot read is logged at debug
// level and skipped; a missing personal home just means no user records.
func Load() (*Registry, error) {
	user, err := LoadScope("user")
	if errors.Is(err, paths.ErrNoUserProfile) {
		user, err = newEmptyRegistry(), nil
	}
	if err != nil {
		return nil, err
	}
	machine, err := LoadScope("machine")
	if errors.Is(err, fs.ErrPermission) {
		if lg := logging.GetLogger(); lg != nil {
			lg.Debug("machine installation registry unreadable: %v", err)
		}
		machine, err = newEmptyRegistry(), nil
	}
	if err != nil {
		return nil, err
	}
	for k, inst := range machine.Installations {
		user.Installations[k] = inst
	}
	if machine.LastUpdated.After(user.LastUpdated) {
		user.LastUpdated = machine.LastUpdated
	}
	return user, nil
}

// machineWritable reports whether this account can write the machine registry
// (without creating anything).
func machineWritable() bool {
	path, _ := scopePath("machine")
	if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		_ = f.Close()
		return true
	}
	if _, err := os.Stat(path); err == nil {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".fontget-write-test-*")
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	return true
}

// legacyMachineRows returns machine-scoped rows found in the legacy personal registries
// (~/.fontget/installation_registry.json) of the process home and, under sudo, the
// invoking user's home. It never modifies those files.
func legacyMachineRows() map[string]*Installation {
	homes := map[string]bool{}
	if h, err := os.UserHomeDir(); err == nil {
		homes[h] = true
	}
	if h, err := paths.Home(); err == nil {
		homes[h] = true
	}
	rows := make(map[string]*Installation)
	for home := range homes {
		data, err := os.ReadFile(filepath.Join(home, ".fontget", FileName))
		if err != nil {
			continue
		}
		var legacy Registry
		if json.Unmarshal(data, &legacy) != nil {
			continue
		}
		if _, err := applyRegistryMigrations(&legacy); err != nil {
			continue
		}
		for k, inst := range legacy.Installations {
			if inst == nil || !isMachineScope(inst.Scope) {
				continue
			}
			if _, dup := rows[k]; !dup {
				normalizeLoadedInstallation(inst)
				rows[k] = inst
			}
		}
	}
	return rows
}

// CopyLegacyMachineRows copies machine-scoped rows from the legacy personal registries
// into the machine registry, skipping IDs already there. It is best effort: if the
// machine registry cannot be written nothing happens and readers fall back to the
// legacy rows. The legacy files are never changed.
func CopyLegacyMachineRows() {
	rows := legacyMachineRows()
	if len(rows) == 0 {
		return
	}
	_ = lockedScope("machine", false, func(path string, _ bool) error {
		reg, err := readFile(path, true)
		if err != nil {
			return err
		}
		added := false
		for k, inst := range rows {
			if _, ok := reg.Installations[k]; !ok {
				reg.Installations[k] = inst
				added = true
			}
		}
		if !added {
			return nil
		}
		return writeFile(path, reg, true)
	})
}

func normalizeLoadedInstallation(inst *Installation) {
	if inst == nil {
		return
	}
	inst.FontID = strings.TrimSpace(inst.FontID)
	inst.CatalogName = strings.TrimSpace(inst.CatalogName)
	inst.InstallationSource = strings.TrimSpace(inst.InstallationSource)
	inst.Scope = strings.TrimSpace(inst.Scope)
	inst.FontGetVersion = strings.TrimSpace(inst.FontGetVersion)
	inst.Families = normalizeFamilyGroups(inst.Families)
}

// Save writes reg to the user-scope registry file.
func Save(reg *Registry) error {
	if reg == nil {
		return fmt.Errorf("nil registry")
	}
	return lockedScope("user", false, func(path string, machine bool) error {
		return writeFile(path, reg, machine)
	})
}

// UpsertParams describes a full or partial install/remove record to persist.
type UpsertParams struct {
	FontID             string
	CatalogName        string
	InstallationSource string
	Scope              string
	FontGetVersion     string
	Files              []InstalledFontFile // currently present tracked files
	Status             string              // empty = complete; incomplete_install | incomplete_remove
	Remaining          []string            // basenames still to install or remove
	LastErrors         []string
}

// UpsertInstallation writes a complete or incomplete installation record.
// An incomplete install with no present files is allowed (Remaining only).
// A complete record requires at least one file.
func UpsertInstallation(p UpsertParams) error {
	if strings.TrimSpace(p.FontID) == "" {
		return fmt.Errorf("empty font_id")
	}
	status := strings.TrimSpace(p.Status)
	flat := normalizeInstalledFiles(p.Files)
	remaining := dedupeStrings(p.Remaining)
	if status == "" && len(remaining) == 0 && len(flat) == 0 {
		return fmt.Errorf("empty files")
	}
	if status != "" && status != StatusIncompleteInstall && status != StatusIncompleteRemove {
		return fmt.Errorf("invalid installation status %q", status)
	}
	key := strings.ToLower(strings.TrimSpace(p.FontID))

	return lockedScope(p.Scope, false, func(path string, machine bool) error {
		reg, err := readFile(path, machine)
		if err != nil {
			return err
		}

		inst := &Installation{
			FontID:             p.FontID,
			CatalogName:        strings.TrimSpace(p.CatalogName),
			InstallationSource: strings.TrimSpace(p.InstallationSource),
			Scope:              strings.TrimSpace(p.Scope),
			InstalledAt:        time.Now().UTC(),
			FontGetVersion:     strings.TrimSpace(p.FontGetVersion),
			Families:           GroupInstalledFiles(flat),
			Status:             status,
			Remaining:          remaining,
			LastErrors:         dedupeStrings(p.LastErrors),
		}
		if status == "" {
			inst.Status = ""
			inst.Remaining = nil
			inst.LastErrors = nil
		}
		reg.Installations[key] = inst
		return writeFile(path, reg, machine)
	})
}

func normalizeInstalledFiles(in []InstalledFontFile) []InstalledFontFile {
	seen := make(map[string]struct{})
	var out []InstalledFontFile
	for _, f := range in {
		p := strings.TrimSpace(f.Path)
		if p == "" {
			continue
		}
		p = filepath.Clean(p)
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, InstalledFontFile{
			Path:           p,
			CatalogVariant: strings.TrimSpace(f.CatalogVariant),
			SFNT: SFNTSnapshot{
				Family:   strings.TrimSpace(f.SFNT.Family),
				Style:    strings.TrimSpace(f.SFNT.Style),
				FullName: strings.TrimSpace(f.SFNT.FullName),
			},
		})
	}
	return out
}

// GroupInstalledFiles buckets flat rows by PreferredFamily and sorts families/files deterministically.
// Exported for maintenance generators; UpsertInstallation uses this after normalization.
func GroupInstalledFiles(flat []InstalledFontFile) []FamilyGroup {
	return groupFlatInstalledFiles(flat)
}

func groupFlatInstalledFiles(flat []InstalledFontFile) []FamilyGroup {
	buckets := make(map[string][]InstalledFace)
	var order []string
	seenFam := make(map[string]struct{})
	for _, f := range flat {
		fam := PreferredFamily(f.SFNT)
		if _, ok := seenFam[fam]; !ok {
			seenFam[fam] = struct{}{}
			order = append(order, fam)
		}
		buckets[fam] = append(buckets[fam], InstalledFace{
			Path:           f.Path,
			Style:          f.SFNT.Style,
			FullName:       f.SFNT.FullName,
			CatalogVariant: f.CatalogVariant,
		})
	}
	groups := make([]FamilyGroup, 0, len(order))
	for _, fam := range order {
		faces := buckets[fam]
		sortFaces(faces)
		groups = append(groups, FamilyGroup{Family: fam, Files: faces})
	}
	sort.Slice(groups, func(i, j int) bool {
		return strings.ToLower(groups[i].Family) < strings.ToLower(groups[j].Family)
	})
	return normalizeFamilyGroups(groups)
}

// PreferredFamily returns the family string used for list matching (same preference as list command).
func PreferredFamily(s SFNTSnapshot) string {
	return strings.TrimSpace(s.Family)
}

func (inst *Installation) eachFace(fn func(InstalledFontFile)) {
	if inst == nil {
		return
	}
	for _, g := range inst.Families {
		fam := strings.TrimSpace(g.Family)
		for _, face := range g.Files {
			fn(InstalledFontFile{
				Path:           face.Path,
				CatalogVariant: face.CatalogVariant,
				SFNT: SFNTSnapshot{
					Family:   fam,
					Style:    strings.TrimSpace(face.Style),
					FullName: strings.TrimSpace(face.FullName),
				},
			})
		}
	}
}

// FlatFiles expands grouped storage into a flat slice (deterministic: family order then face order).
func (inst *Installation) FlatFiles() []InstalledFontFile {
	if inst == nil {
		return nil
	}
	var out []InstalledFontFile
	inst.eachFace(func(f InstalledFontFile) {
		out = append(out, f)
	})
	return out
}

// HasFaces reports whether any installed file paths are recorded.
func (inst *Installation) HasFaces() bool {
	if inst == nil {
		return false
	}
	for _, g := range inst.Families {
		if len(g.Files) > 0 {
			return true
		}
	}
	return false
}

// IsComplete reports a finished install with no remaining work recorded.
// Incomplete installs must never satisfy the "already installed" shortcut.
func (inst *Installation) IsComplete() bool {
	if inst == nil || !inst.HasFaces() {
		return false
	}
	return strings.TrimSpace(inst.Status) == "" && len(inst.Remaining) == 0
}

// IsIncomplete reports interrupted install or remove work.
func (inst *Installation) IsIncomplete() bool {
	if inst == nil {
		return false
	}
	s := strings.TrimSpace(inst.Status)
	return s == StatusIncompleteInstall || s == StatusIncompleteRemove
}

// RemoveInstallation deletes the record for fontID (case-insensitive) from the registry
// file of scope ("machine", otherwise user) only.
func RemoveInstallation(fontID, scope string) error {
	key := strings.ToLower(strings.TrimSpace(fontID))
	if key == "" {
		return nil
	}
	return lockedScope(scope, false, func(path string, machine bool) error {
		reg, err := readFile(path, machine)
		if err != nil {
			return err
		}
		delete(reg.Installations, key)
		return writeFile(path, reg, machine)
	})
}

// FindByFontID returns the installation for fontID or nil.
func (reg *Registry) FindByFontID(fontID string) *Installation {
	if reg == nil || reg.Installations == nil {
		return nil
	}
	key := strings.ToLower(strings.TrimSpace(fontID))
	return reg.Installations[key]
}

// PathIndex maps normalized absolute paths (see NormalizePathKey) to installations.
func (reg *Registry) PathIndex() map[string]*Installation {
	out := make(map[string]*Installation)
	if reg == nil || reg.Installations == nil {
		return out
	}
	for _, inst := range reg.Installations {
		if inst == nil {
			continue
		}
		inst.eachFace(func(f InstalledFontFile) {
			k := NormalizePathKey(f.Path)
			if k != "" {
				out[k] = inst
			}
		})
	}
	return out
}

// FamilyInstallationsIndex maps lowercase preferred SFNT family to installations that declare at least one face with that family.
// Multiple installations under one key indicate ambiguous family-key merge; callers should fall back to path index only.
func (reg *Registry) FamilyInstallationsIndex() map[string][]*Installation {
	out := make(map[string][]*Installation)
	if reg == nil || reg.Installations == nil {
		return out
	}
	for _, inst := range reg.Installations {
		if inst == nil {
			continue
		}
		seenFam := make(map[string]struct{})
		inst.eachFace(func(f InstalledFontFile) {
			k := strings.ToLower(strings.TrimSpace(PreferredFamily(f.SFNT)))
			if k == "" {
				return
			}
			if _, dup := seenFam[k]; dup {
				return
			}
			seenFam[k] = struct{}{}
			out[k] = appendUniqueInstallation(out[k], inst)
		})
	}
	return out
}

func appendUniqueInstallation(slice []*Installation, inst *Installation) []*Installation {
	for _, x := range slice {
		if x == inst {
			return slice
		}
	}
	return append(slice, inst)
}

// NormalizePathKey canonicalizes a path for cross-checking with ParsedFont.Path.
func NormalizePathKey(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return strings.ToLower(p)
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// canonicalFontDir normalizes a font directory for comparison (Clean + EvalSymlinks when possible).
func canonicalFontDir(d string) string {
	d = filepath.Clean(strings.TrimSpace(d))
	if d == "" {
		return ""
	}
	if sy, err := filepath.EvalSymlinks(d); err == nil && sy != "" {
		d = filepath.Clean(sy)
	}
	return d
}

// DirContainsFontFile reports whether parent is the directory of p after canonicalization.
func DirContainsFontFile(parent, fontFile string) bool {
	parent = canonicalFontDir(parent)
	if parent == "" {
		return false
	}
	p := filepath.Clean(strings.TrimSpace(fontFile))
	if p == "" {
		return false
	}
	if sy, err := filepath.EvalSymlinks(p); err == nil && sy != "" {
		p = filepath.Clean(sy)
	}
	dp := canonicalFontDir(filepath.Dir(p))
	return strings.EqualFold(dp, parent)
}

// BasenamesForDir returns base filenames for paths under fontDir (for platform RemoveFont).
func (inst *Installation) BasenamesForDir(fontDir string) []string {
	if inst == nil {
		return nil
	}
	fontDirCanon := canonicalFontDir(fontDir)
	var out []string
	inst.eachFace(func(f InstalledFontFile) {
		if DirContainsFontFile(fontDirCanon, f.Path) {
			out = append(out, filepath.Base(f.Path))
		}
	})
	return dedupeStrings(out)
}
