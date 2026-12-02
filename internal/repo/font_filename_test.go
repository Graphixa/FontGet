package repo

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateFontFileName(t *testing.T) {
	tests := []struct {
		name, variant, url, want string
	}{
		{"Roboto", "Black", "https://example.com/Roboto-Black.ttf", "Roboto-Black.ttf"},
		{"Open Sans", "Regular", "https://example.com/a.ttf?raw=1", "OpenSans.ttf"},
		{"Fira Code", "Fira Code Bold", "https://example.com/f.OTF", "FiraCode-Bold.otf"},
		{"Evil", "Regular", "https://example.com/payload.bat", "Evil.ttf"},
		{"Evil", "Regular", "https://example.com/a.ttf:stream", "Evil.ttf"},
		{"../../victim", "Regular", "https://example.com/x.ttf", "....victim.ttf"},
		{`..\..\Start Menu\Programs\Startup\x`, "Regular", "https://example.com/x.ttf", "....StartMenuProgramsStartupx.ttf"},
		{"x", "../../../etc/passwd", "https://example.com/x.ttf", "x-......etcpasswd.ttf"},
		{"/", "", "https://example.com/x.ttf", "Font.ttf"},
	}
	for _, tt := range tests {
		got := createFontFileName(tt.name, tt.variant, tt.url)
		if got != tt.want {
			t.Errorf("createFontFileName(%q, %q, %q) = %q, want %q", tt.name, tt.variant, tt.url, got, tt.want)
		}
		if !isPlainFileName(got) {
			t.Errorf("createFontFileName(%q, %q, %q) = %q is not a plain filename", tt.name, tt.variant, tt.url, got)
		}
	}
}

func TestArchiveFileName(t *testing.T) {
	tests := map[string]string{
		"https://example.com/releases/CascadiaCode.zip": "CascadiaCode.zip",
		"https://example.com/f.zip?token=a/b":           "f.zip",
		"https://example.com/fontfacekit/roboto":        "roboto",
		`https://example.com/a\..\..\evil.zip`:          "a....evil.zip",
		"https://example.com/..":                        "download",
		"https://example.com/":                          "download",
	}
	for in, want := range tests {
		if got := archiveFileName(in); got != want {
			t.Errorf("archiveFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDownloadFont_RejectsUnsafePath(t *testing.T) {
	for _, p := range []string{"", "..", "../x.ttf", `..\x.ttf`, "sub/x.ttf", "C:x.ttf"} {
		font := &FontFile{Name: "Test", Path: p, DownloadURL: "https://example.invalid/x.ttf"}
		if _, err := DownloadFont(font, t.TempDir(), nil); err == nil {
			t.Errorf("DownloadFont with Path %q: expected error", p)
		}
	}
}

func TestDownloadAndExtractFont_ManifestNameCannotEscapeStaging(t *testing.T) {
	root := t.TempDir()
	staging := filepath.Join(root, "staging")
	victim := filepath.Join(root, "victim.txt")
	if err := os.WriteFile(victim, []byte("user data"), 0644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("attacker bytes"))
	}))
	defer srv.Close()

	// From staging/attempt-N-*/ this name resolved to root/victim.txt before sanitization.
	font := &FontFile{Name: "../../victim", Variant: "Regular", DownloadURL: srv.URL + "/x.txt"}
	_, _ = DownloadAndExtractFont(font, staging, nil)

	b, err := os.ReadFile(victim)
	if err != nil || string(b) != "user data" {
		t.Fatalf("file outside staging dir was modified: content=%q err=%v", b, err)
	}
}
