package platform

import (
	"os/exec"
	"testing"
)

func TestOpenURL_Invalid(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		"",
		"not-a-url",
		"https://",
		"javascript:alert(1)",
		"file:///C:/Windows/System32/calc.exe",
		"https://example.com/?q=a b",
		"https://example.com/?q=a\"b",
		"https://example.com/\tx",
	} {
		if _, err := parseBrowserURL(raw); err == nil {
			t.Errorf("parseBrowserURL(%q): expected error", raw)
		}
	}
}

func TestOpenURL_EscapesPath(t *testing.T) {
	t.Parallel()
	got, err := parseBrowserURL(`https://example.com/a b"c`)
	if err != nil || got != "https://example.com/a%20b%22c" {
		t.Fatalf("parseBrowserURL = %q, %v", got, err)
	}
}

func TestOpenURL_PassesURLAsSingleArgumentWithoutShell(t *testing.T) {
	var got *exec.Cmd
	prev := startCommand
	startCommand = func(cmd *exec.Cmd) error { got = cmd; return nil }
	t.Cleanup(func() { startCommand = prev })

	const raw = "https://example.com/font?a=1&whoami|calc"
	if err := OpenURL(raw); err != nil {
		t.Fatalf("OpenURL: %v", err)
	}
	if got == nil {
		t.Fatal("no command started")
	}
	for _, arg := range got.Args {
		switch arg {
		case "cmd", "cmd.exe", "/c", "start", "sh", "-c":
			t.Fatalf("URL must not be routed through a shell, args=%q", got.Args)
		}
	}
	if last := got.Args[len(got.Args)-1]; last != raw {
		t.Fatalf("URL argument = %q, want %q", last, raw)
	}
}
