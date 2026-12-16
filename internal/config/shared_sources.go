package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"fontget/internal/paths"
)

// sharedSourcesFile is the admin-defined source list in the machine directory.
// It holds only name/url/prefix/priority/enabled/filename for each source.
type sharedSourcesFile struct {
	Sources map[string]SourceConfig `json:"sources"`
}

func sharedSourcesPath() string {
	return filepath.Join(paths.MachineDir(), "manifest.json")
}

// LoadSharedSources reads the machine-wide source list. A missing file is an empty list.
func LoadSharedSources() (map[string]SourceConfig, error) {
	data, err := os.ReadFile(sharedSourcesPath())
	if os.IsNotExist(err) {
		return map[string]SourceConfig{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read shared sources: %w", err)
	}
	var f sharedSourcesFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse shared sources %q: %w", sharedSourcesPath(), err)
	}
	if f.Sources == nil {
		f.Sources = map[string]SourceConfig{}
	}
	return f.Sources, nil
}

// SaveSharedSources writes the machine-wide source list (dir 0755, file 0644).
// It fails when the caller cannot write to the machine directory.
func SaveSharedSources(srcs map[string]SourceConfig) error {
	path := sharedSourcesPath()
	clean := make(map[string]SourceConfig, len(srcs))
	for name, s := range srcs {
		clean[name] = SourceConfig{URL: s.URL, Prefix: s.Prefix, Enabled: s.Enabled, Filename: s.Filename, Priority: s.Priority}
	}
	data, err := json.MarshalIndent(sharedSourcesFile{Sources: clean}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal shared sources: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("cannot write the shared source list in %s (administrator rights required): %w", filepath.Dir(path), err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("cannot write the shared source list in %s (administrator rights required): %w", filepath.Dir(path), err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cannot write the shared source list %s (administrator rights required): %w", path, err)
	}
	return os.Chmod(path, 0o644)
}

// SourceOrigin reports where a source in the merged view comes from: "built-in", "shared" or "personal".
func SourceOrigin(name string, s SourceConfig) string {
	switch {
	case s.Shared:
		return "shared"
	case IsBuiltInSource(name):
		return "built-in"
	}
	return "personal"
}

// findSourceClash returns the name of a source (other than except) that uses the
// same name or prefix (case-insensitive), and which field clashed.
func findSourceClash(srcs map[string]SourceConfig, name, prefix, except string) (field, other string) {
	for n, s := range srcs {
		if n == except {
			continue
		}
		if strings.EqualFold(n, name) {
			return "name", n
		}
		if prefix != "" && strings.EqualFold(s.Prefix, prefix) {
			return "prefix", n
		}
	}
	return "", ""
}

// SourceClash returns a user-facing message when name or prefix is already used by
// a source in the merged view (ignoring the source called except), or "".
func SourceClash(m *Manifest, name, prefix, except string) string {
	field, other := findSourceClash(m.Sources, name, prefix, except)
	if field == "" {
		return ""
	}
	value := name
	if field == "prefix" {
		value = prefix
	}
	return fmt.Sprintf("%s %q is already used by a %s source", field, value, SourceOrigin(other, m.Sources[other]))
}

var warnedOnce sync.Map

func warnOnce(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	if _, dup := warnedOnce.LoadOrStore(msg, true); !dup {
		fmt.Fprintf(os.Stderr, "fontget: warning: %s\n", msg)
	}
}

// mergeSharedSources adds the machine-wide sources to m. Built-in sources win over
// shared ones; shared sources win over personal ones (the personal source is
// skipped with a warning). An unreadable shared list is ignored with a warning.
func mergeSharedSources(m *Manifest) {
	shared, err := LoadSharedSources()
	if err != nil {
		warnOnce("ignoring shared sources: %v", err)
		return
	}
	names := make([]string, 0, len(shared))
	for n := range shared {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		s := shared[name]
		s.Shared = true
		skip := false
		for {
			field, other := findSourceClash(m.Sources, name, s.Prefix, "")
			if field == "" {
				break
			}
			if o := m.Sources[other]; o.Shared || IsBuiltInSource(other) {
				warnOnce("shared source %q ignored: its %s is already used by %s source %q", name, field, SourceOrigin(other, o), other)
				skip = true
				break
			}
			warnOnce("personal source %q skipped: its %s is used by shared source %q", other, field, name)
			if m.shadowed == nil {
				m.shadowed = make(map[string]SourceConfig)
			}
			m.shadowed[other] = m.Sources[other]
			delete(m.Sources, other)
		}
		if !skip {
			m.Sources[name] = s
		}
	}
}
