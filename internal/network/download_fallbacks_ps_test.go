package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func lookPowerShell(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"pwsh", "powershell"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	t.Skip("PowerShell not installed")
	return ""
}

func TestRunPowerShell_DownloadsWithHeaders(t *testing.T) {
	psPath := lookPowerShell(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "it's ok" || r.UserAgent() != "fontget-test" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()

	out := filepath.Join(t.TempDir(), "out.bin")
	_, err := runPowerShell(context.Background(), execRunner{}, psPath, srv.URL+"/font.ttf", out, DownloadFallbackOptions{
		UserAgent: "fontget-test",
		Headers:   map[string]string{"X-Test": "it's ok"},
	})
	if err != nil {
		t.Fatalf("runPowerShell: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "payload" {
		t.Fatalf("downloaded content = %q, err=%v", b, err)
	}
}

func TestRunPowerShell_URLCannotInjectScript(t *testing.T) {
	psPath := lookPowerShell(t)
	dir := t.TempDir()
	if strings.ContainsAny(dir, " '\u2018\u2019") {
		t.Skip("temp dir contains characters that break the injection payload")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer srv.Close()

	marker := filepath.Join(dir, "injected")
	// PowerShell treats U+2019 as a single quote, so this closes a '...' literal.
	url := srv.URL + "/a\u2019; New-Item -ItemType File -Path " + marker + "; \u2019"
	_, _ = runPowerShell(context.Background(), execRunner{}, psPath, url, filepath.Join(dir, "out.bin"), DownloadFallbackOptions{})

	if _, err := os.Stat(marker); err == nil {
		t.Fatal("download URL was executed as PowerShell code")
	}
}
