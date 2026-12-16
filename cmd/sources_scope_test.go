package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fontget/internal/config"
	"fontget/internal/testutil"

	"github.com/spf13/cobra"
)

func sourcesTestCmd(t *testing.T, flags map[string]string) *cobra.Command {
	t.Helper()
	c := &cobra.Command{}
	for _, f := range []string{"name", "url", "prefix", "scope"} {
		c.Flags().String(f, "", "")
	}
	c.Flags().Int("priority", 0, "")
	c.Flags().Bool("force", false, "")
	c.Flags().Bool("yes", false, "")
	for k, v := range flags {
		if err := c.Flags().Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func personalSourceNames(t *testing.T, home string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, ".fontget", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSourcesScopeMachineAndUser(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	writeSourcesManifest(t, home, nil)

	// Machine scope writes the shared list, not the personal manifest.
	add := sourcesTestCmd(t, map[string]string{"name": "Corp", "url": "https://example.com/corp.json", "prefix": "corp", "scope": "machine"})
	if _, err := captureStdout(t, func() error { return runSourcesAdd(add, nil) }); err != nil {
		t.Fatal(err)
	}
	shared, err := config.LoadSharedSources()
	if err != nil || shared["Corp"].Prefix != "corp" {
		t.Fatalf("shared list = %+v, %v", shared, err)
	}
	if strings.Contains(personalSourceNames(t, home), "Corp") {
		t.Fatal("shared source written to the personal manifest")
	}

	// The default (user) scope rejects a clash with a shared source, clearly.
	clash := sourcesTestCmd(t, map[string]string{"name": "Mine", "url": "https://example.com/mine.json", "prefix": "corp"})
	out, err := captureStdout(t, func() error { return runSourcesAdd(clash, nil) })
	if err == nil || !strings.Contains(strings.ToLower(out), `prefix "corp" is already used by a shared source`) {
		t.Fatalf("clash: err=%v out=%q", err, out)
	}

	// Personal source works and lands in the personal manifest.
	mine := sourcesTestCmd(t, map[string]string{"name": "Mine", "url": "https://example.com/mine.json", "prefix": "mine"})
	if _, err := captureStdout(t, func() error { return runSourcesAdd(mine, nil) }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(personalSourceNames(t, home), "Mine") {
		t.Fatal("personal source missing from personal manifest")
	}

	// A person cannot edit, remove, enable or disable a shared source.
	for name, run := range map[string]func() error{
		"remove": func() error {
			return runSourcesRemove(sourcesTestCmd(t, map[string]string{"name": "corp", "yes": "true"}), nil)
		},
		"set": func() error {
			return runSourcesSet(sourcesTestCmd(t, map[string]string{"name": "Corp", "url": "https://example.com/x.json"}), nil)
		},
		"enable":  func() error { return runSourcesEnable(sourcesTestCmd(t, map[string]string{"name": "Corp"}), nil) },
		"disable": func() error { return runSourcesDisable(sourcesTestCmd(t, map[string]string{"name": "Corp"}), nil) },
	} {
		out, err := captureStdout(t, run)
		if err == nil || !strings.Contains(strings.ToLower(out), "shared by an administrator") {
			t.Fatalf("%s on shared source: err=%v out=%q", name, err, out)
		}
	}

	// --scope machine removes it again.
	rm := sourcesTestCmd(t, map[string]string{"name": "corp", "yes": "true", "scope": "machine"})
	if _, err := captureStdout(t, func() error { return runSourcesRemove(rm, nil) }); err != nil {
		t.Fatal(err)
	}
	if shared, _ := config.LoadSharedSources(); len(shared) != 0 {
		t.Fatalf("shared list after remove = %+v", shared)
	}
}

func TestSourcesScopeDefaultsToMachineWithoutProfile(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")

	add := sourcesTestCmd(t, map[string]string{"name": "Corp", "url": "https://example.com/corp.json"})
	if _, err := captureStdout(t, func() error { return runSourcesAdd(add, nil) }); err != nil {
		t.Fatal(err)
	}
	shared, err := config.LoadSharedSources()
	if err != nil || shared["Corp"].Prefix != "corp" {
		t.Fatalf("shared list = %+v, %v", shared, err)
	}
}

func TestSourcesInvalidScope(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	writeSourcesManifest(t, home, nil)
	add := sourcesTestCmd(t, map[string]string{"name": "X", "url": "https://example.com/x.json", "scope": "all"})
	out, err := captureStdout(t, func() error { return runSourcesAdd(add, nil) })
	if err == nil || !strings.Contains(strings.ToLower(out), "invalid scope") {
		t.Fatalf("err=%v out=%q", err, out)
	}
}
