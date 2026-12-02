package platform

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/image/font/sfnt"
)

// InstallationScope defines where fonts should be installed
type InstallationScope string

const (
	// UserScope installs fonts for the current user only
	UserScope InstallationScope = "user"
	// MachineScope installs fonts system-wide
	MachineScope InstallationScope = "machine"
)

// InstallFailPoint is a test-only hook that stops an install after the named step.
type InstallFailPoint string

const (
	InstallFailNone           InstallFailPoint = ""
	InstallFailCopyAfterWrite InstallFailPoint = "copy-after-write"
	InstallFailReplace        InstallFailPoint = "replace"
	InstallFailRegister       InstallFailPoint = "register"
)

// FileMutation records destination and registration changes so a package can roll them back.
type FileMutation struct {
	DestPath   string
	BackupPath string
	Created    bool
	Replaced   bool

	FontName string
	Scope    InstallationScope

	// ResourceRegistered is true after a successful AddFontResource for DestPath.
	ResourceRegistered bool
	// PriorResourceRemoved is true when an existing registration was cleared before replacement.
	PriorResourceRemoved bool
	// RegistryAdded is true after a successful Fonts registry write for FontName.
	RegistryAdded bool

	// ArtifactPaths are unique disposable staging files owned by this mutation.
	ArtifactPaths []string

	// UndoRegistration, when set, undoes registrations for this mutation (tests and platforms).
	// When nil, platform undoFontRegistration is used.
	UndoRegistration func() error
	// RestoreRegistration restores prior registration after file restore. Nil uses platform helper.
	RestoreRegistration func() error
}

// InstallFontOptions configures InstallFont. A nil opts value keeps legacy behavior (run post-install cache/notify after each InstallFont).
type InstallFontOptions struct {
	// Context bounds recovery cache commands. Nil uses a background context.
	// File operations and native registration remain synchronous.
	Context context.Context
	// SkipPostInstallCacheRefresh skips the per-install OS font cache update / Windows WM_FONTCHANGE notification.
	// Use with FlushFontCache(scope) once after installing multiple files in one batch.
	SkipPostInstallCacheRefresh bool
	// Mutation, when non-nil, is filled with the destination change performed by this call.
	Mutation *FileMutation
	// FailPoint is a test hook. Production code must leave it empty.
	FailPoint InstallFailPoint
}

// RemoveFontOptions configures RemoveFont. A nil opts value keeps legacy behavior (run post-remove cache/notify after each RemoveFont).
type RemoveFontOptions struct {
	// SkipPostRemoveCacheRefresh skips the per-remove OS font cache update / Windows WM_FONTCHANGE notification.
	// Use with FlushFontCache(scope) once after removing multiple files in one batch.
	SkipPostRemoveCacheRefresh bool
	// UnregisterOnly removes registration (e.g. RemoveFontResource) but does not delete the file.
	// Batch remove: unregister all → FlushFontCache → delete, so Windows releases locks first.
	UnregisterOnly bool
}

// FontManager defines the interface for platform-specific font operations
type FontManager interface {
	// InstallFont installs a font file to the system. Pass opts.SkipPostInstallCacheRefresh on all but the last
	// install in a batch, then call FlushFontCache once; or pass skip on every file in a batch and FlushFontCache after the loop.
	InstallFont(fontPath string, scope InstallationScope, force bool, opts *InstallFontOptions) error
	// FlushFontCache runs a single post-install font cache refresh for the scope (e.g. macOS fontd, Linux fc-cache, Windows font change broadcast).
	FlushFontCache(scope InstallationScope) error
	// RemoveFont removes a font from the system
	RemoveFont(fontName string, scope InstallationScope, opts *RemoveFontOptions) error
	// GetFontDir returns the system's font directory for the given scope
	GetFontDir(scope InstallationScope) string
	// RequiresElevation returns whether the given scope requires elevation
	RequiresElevation(scope InstallationScope) bool
	// IsElevated checks if the current process is running with elevated privileges
	IsElevated() (bool, error)
	// GetElevationCommand returns the command to run the current process with elevation
	GetElevationCommand() (string, []string, error)
}

// Common helper functions
func copyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("failed to get source file info: %w", err)
	}

	dstFile, err := os.OpenFile(dst, os.O_RDWR|os.O_CREATE|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return fmt.Errorf("failed to copy file: %w", err)
	}
	if err := dstFile.Sync(); err != nil {
		return fmt.Errorf("failed to sync destination file: %w", err)
	}
	return nil
}

// getFontName extracts the font filename from the path
func getFontName(fontPath string) string {
	return filepath.Base(fontPath)
}

// ListInstalledFonts returns font files under dir as paths relative to dir.
// Directories are scanned with ReadDir (no per-file Stat). Nested folders are
// included; on typical Windows user/system font dirs the tree is flat.
func ListInstalledFonts(dir string) ([]string, error) {
	fonts, err := collectFontFiles(dir, "")
	if err != nil {
		return nil, fmt.Errorf("failed to list fonts: %w", err)
	}
	return fonts, nil
}

func collectFontFiles(root, rel string) ([]string, error) {
	path := root
	if rel != "" {
		path = filepath.Join(root, rel)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var fonts []string
	for _, e := range entries {
		name := e.Name()
		childRel := name
		if rel != "" {
			childRel = filepath.Join(rel, name)
		}
		if e.IsDir() {
			nested, err := collectFontFiles(root, childRel)
			if err != nil {
				return nil, err
			}
			fonts = append(fonts, nested...)
			continue
		}
		if isFontFile(strings.ToLower(filepath.Ext(name))) {
			fonts = append(fonts, childRel)
		}
	}
	return fonts, nil
}

// isFontFile checks if the file extension indicates a font file
func isFontFile(ext string) bool {
	switch ext {
	case ".ttf", ".otf", ".ttc", ".otc", ".pfb", ".pfm", ".pfa", ".bdf", ".pcf", ".psf", ".psfu":
		return true
	default:
		return false
	}
}

// OpenDirectory opens a directory using the platform's default file manager
func OpenDirectory(path string) error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default: // Linux and others
		cmd = exec.Command("xdg-open", path)
	}

	return cmd.Start()
}

// startCommand launches a prepared command; tests replace it to avoid opening a browser.
var startCommand = func(cmd *exec.Cmd) error { return cmd.Start() }

// OpenURL opens an http(s) URL in the system default browser.
func OpenURL(rawURL string) error {
	u, err := parseBrowserURL(rawURL)
	if err != nil {
		return err
	}
	return startCommand(browserCommand(u))
}

func parseBrowserURL(rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", fmt.Errorf("empty URL")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("URL must start with http:// or https://")
	}
	s := u.String()
	if strings.ContainsFunc(s, func(r rune) bool { return r == '"' || unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", fmt.Errorf("URL contains invalid characters")
	}
	return s, nil
}

// browserCommand never routes the URL through a shell: cmd.exe would treat
// characters such as & and | in manifest-supplied URLs as command separators.
func browserCommand(u string) *exec.Cmd {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	case "darwin":
		return exec.Command("open", u)
	default:
		return exec.Command("xdg-open", u)
	}
}

// FontMetadata represents extracted font metadata
type FontMetadata struct {
	FamilyName        string
	StyleName         string
	FullName          string
	TypographicFamily string // raw NameID16 if present
	TypographicStyle  string // raw NameID17 if present
}

// ErrInvalidFontFile indicates that the file is not a valid font file
var ErrInvalidFontFile = &InvalidFontFileError{}

// InvalidFontFileError represents an error indicating an invalid font file
type InvalidFontFileError struct {
	msg string
}

func (e *InvalidFontFileError) Error() string {
	if e.msg != "" {
		return e.msg
	}
	return "invalid font file"
}

func (e *InvalidFontFileError) Unwrap() error {
	return nil
}

// ExtractFontMetadata extracts font family and style names from a font file
func ExtractFontMetadata(fontPath string) (*FontMetadata, error) {
	// Basic file validation: check if file exists and is readable
	info, err := os.Stat(fontPath)
	if err != nil {
		return nil, fmt.Errorf("failed to access font file: %w", err)
	}

	// Check if file is empty (size 0)
	if info.Size() == 0 {
		return nil, fmt.Errorf("%w: file is empty", ErrInvalidFontFile)
	}

	// Early font type detection - check file extension first
	ext := strings.ToLower(filepath.Ext(fontPath))
	if !isFontFile(ext) {
		// Not a font file, use filename parsing directly
		filename := filepath.Base(fontPath)
		family, style := parseFontNameImproved(filename)
		return &FontMetadata{
			FamilyName: family,
			StyleName:  style,
			FullName:   family + " " + style,
		}, nil
	}

	// Try header-only approach first for better performance
	metadata, err := extractFontMetadataHeaderOnly(fontPath)
	if err == nil {
		return metadata, nil
	}

	// Check if the error indicates an invalid font file (not just parsing issues)
	// Errors like "failed to open", "failed to read", "invalid SFNT header", "name table not found"
	// indicate the file is invalid/corrupted
	if isInvalidFontError(err) {
		return nil, fmt.Errorf("%w: %w", ErrInvalidFontFile, err)
	}

	// Fall back to full file reading if header-only fails
	return extractFontMetadataFullFile(fontPath)
}

// isInvalidFontError checks if an error indicates the font file is invalid/corrupted
// vs a parsing issue that might still allow fallback
func isInvalidFontError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	// These errors indicate the file structure is invalid
	invalidErrors := []string{
		"failed to open font file",
		"failed to read font file",
		"failed to read SFNT header",
		"invalid SFNT header",
		"invalid number of tables",
		"failed to read table directory",
		"name table not found",
		"failed to read name table",
		"name table too short",
		"insufficient name data in name table",
	}
	for _, invalidErr := range invalidErrors {
		if strings.Contains(errStr, invalidErr) {
			return true
		}
	}
	return false
}

// extractFontMetadataHeaderOnly attempts to extract font metadata by reading only the header and name table
func extractFontMetadataHeaderOnly(fontPath string) (*FontMetadata, error) {
	file, err := os.Open(fontPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open font file: %w", err)
	}
	defer file.Close()
	return extractFontMetadataAt(file)
}

// fontMetadataFromBytes reads SFNT names from an in-memory font (zip members).
func fontMetadataFromBytes(data []byte, filename string) (*FontMetadata, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: file is empty", ErrInvalidFontFile)
	}
	metadata, err := extractFontMetadataAt(bytes.NewReader(data))
	if err == nil {
		return metadata, nil
	}
	if isInvalidFontError(err) {
		return nil, fmt.Errorf("%w: %w", ErrInvalidFontFile, err)
	}
	return extractFontMetadataFromData(data, filename)
}

func extractFontMetadataAt(r io.ReaderAt) (*FontMetadata, error) {
	// Read SFNT header (first 12 bytes)
	header := make([]byte, 12)
	if _, err := r.ReadAt(header, 0); err != nil {
		return nil, fmt.Errorf("failed to read SFNT header: %w", err)
	}

	// Check if it's a valid SFNT font
	if len(header) < 12 {
		return nil, fmt.Errorf("invalid SFNT header")
	}

	// Read number of tables (bytes 4-6)
	numTables := int(header[4])<<8 | int(header[5])
	if numTables < 1 || numTables > 100 { // Sanity check
		return nil, fmt.Errorf("invalid number of tables: %d", numTables)
	}

	// Read table directory (16 bytes per table)
	tableDirSize := numTables * 16
	tableDir := make([]byte, tableDirSize)
	if _, err := r.ReadAt(tableDir, 12); err != nil {
		return nil, fmt.Errorf("failed to read table directory: %w", err)
	}

	// Find the 'name' table
	var nameTableOffset, nameTableLength int
	for i := 0; i < numTables; i++ {
		offset := i * 16
		// Check if this is the 'name' table (tag is first 4 bytes)
		if string(tableDir[offset:offset+4]) == "name" {
			// Read offset and length (bytes 8-12 and 12-16)
			nameTableOffset = int(tableDir[offset+8])<<24 | int(tableDir[offset+9])<<16 |
				int(tableDir[offset+10])<<8 | int(tableDir[offset+11])
			nameTableLength = int(tableDir[offset+12])<<24 | int(tableDir[offset+13])<<16 |
				int(tableDir[offset+14])<<8 | int(tableDir[offset+15])
			break
		}
	}

	if nameTableOffset == 0 {
		return nil, fmt.Errorf("name table not found")
	}

	// Read the name table
	nameTableData := make([]byte, nameTableLength)
	if _, err := r.ReadAt(nameTableData, int64(nameTableOffset)); err != nil {
		return nil, fmt.Errorf("failed to read name table: %w", err)
	}

	// Parse the name table to extract font names
	return parseNameTable(nameTableData)
}

// extractFontMetadataFullFile falls back to reading the entire font file
func extractFontMetadataFullFile(fontPath string) (*FontMetadata, error) {
	fontData, err := os.ReadFile(fontPath)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read font file: %w", ErrInvalidFontFile, err)
	}
	return extractFontMetadataFromData(fontData, filepath.Base(fontPath))
}

func extractFontMetadataFromData(fontData []byte, filename string) (*FontMetadata, error) {
	if len(fontData) == 0 {
		return nil, fmt.Errorf("%w: file is empty", ErrInvalidFontFile)
	}

	font, err := sfnt.Parse(fontData)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to parse font file: %w", ErrInvalidFontFile, err)
	}

	var buf sfnt.Buffer
	metadata := &FontMetadata{}

	// Extract family name
	familyName, err := font.Name(&buf, sfnt.NameIDFamily)
	if err != nil || familyName == "" {
		// If we can't get the family name, fall back to filename parsing
		family, _ := parseFontNameImproved(filename)
		metadata.FamilyName = family
	} else {
		metadata.FamilyName = familyName
	}

	// Extract style name
	styleName, err := font.Name(&buf, sfnt.NameIDSubfamily)
	if err != nil || styleName == "" {
		// If we can't get the style name, fall back to filename parsing
		_, style := parseFontNameImproved(filename)
		metadata.StyleName = style
	} else {
		metadata.StyleName = styleName
	}

	// Extract full name
	fullName, err := font.Name(&buf, sfnt.NameIDFull)
	if err != nil || fullName == "" {
		// If we can't get the full name, combine family and style
		metadata.FullName = metadata.FamilyName + " " + metadata.StyleName
	} else {
		metadata.FullName = fullName
	}

	return metadata, nil
}

// parseNameTable parses the name table data to extract font names
func parseNameTable(nameTableData []byte) (*FontMetadata, error) {
	if len(nameTableData) < 6 {
		return nil, fmt.Errorf("name table too short")
	}

	// Read name table header
	count := int(nameTableData[2])<<8 | int(nameTableData[3])
	stringOffset := int(nameTableData[4])<<8 | int(nameTableData[5])

	if count == 0 || stringOffset >= len(nameTableData) {
		return nil, fmt.Errorf("invalid name table format")
	}

	metadata := &FontMetadata{}

	// Parse name records
	var typographicFamily string
	var legacyFamily string
	var typographicStyle string
	var legacyStyle string
	// Preferred (Microsoft/English) variants
	var prefTypoFamily string
	var prefTypoStyle string
	var prefLegacyFamily string
	var prefLegacyStyle string
	var utf16Scratch []uint16
	for i := 0; i < count; i++ {
		recordOffset := 6 + (i * 12)
		if recordOffset+12 > len(nameTableData) {
			break
		}

		// Read name record
		platformID := int(nameTableData[recordOffset])<<8 | int(nameTableData[recordOffset+1])
		_ = int(nameTableData[recordOffset+2])<<8 | int(nameTableData[recordOffset+3]) // encodingID (unused)
		languageID := int(nameTableData[recordOffset+4])<<8 | int(nameTableData[recordOffset+5])
		nameID := int(nameTableData[recordOffset+6])<<8 | int(nameTableData[recordOffset+7])
		length := int(nameTableData[recordOffset+8])<<8 | int(nameTableData[recordOffset+9])
		offset := int(nameTableData[recordOffset+10])<<8 | int(nameTableData[recordOffset+11])

		// Process common platforms: Microsoft(3), Unicode(0), Macintosh(1)
		if platformID != 3 && platformID != 0 && platformID != 1 {
			continue
		}

		// Fast skip: only decode name strings we might use.
		// Name IDs used:
		// - 16/17: typographic family/style
		// - 1/2: legacy family/subfamily
		// - 4: full name (optional)
		switch nameID {
		case 1, 2, 4, 16, 17:
			// continue
		default:
			continue
		}

		// Calculate actual string offset
		stringStart := stringOffset + offset
		stringEnd := stringStart + length

		if stringEnd > len(nameTableData) {
			continue
		}

		// Extract the string
		stringData := nameTableData[stringStart:stringEnd]
		var name string

		switch platformID {
		case 3, 0:
			// Unicode (UTF-16BE)
			name = decodeUTF16BEToString(stringData, &utf16Scratch)
		case 1:
			// Macintosh Roman (single-byte); best-effort cast
			name = string(stringData)
		}

		// Accumulate raw candidates, decide after loop
		isPreferred := (platformID == 3 && languageID == 1033)
		switch nameID {
		case 16:
			if name != "" {
				typographicFamily = name
				if isPreferred {
					prefTypoFamily = name
				}
			}
		case 1:
			if name != "" {
				if legacyFamily == "" {
					legacyFamily = name
				}
				if isPreferred && prefLegacyFamily == "" {
					prefLegacyFamily = name
				}
			}
		case 17:
			if name != "" {
				typographicStyle = name
				if isPreferred {
					prefTypoStyle = name
				}
			}
		case 2:
			if name != "" {
				if legacyStyle == "" {
					legacyStyle = name
				}
				if isPreferred && prefLegacyStyle == "" {
					prefLegacyStyle = name
				}
			}
		case 4:
			if metadata.FullName == "" && name != "" {
				metadata.FullName = name
			}
		}

		// Early-exit once we have the best possible family+style values.
		// Preferred typographic family/style (Microsoft, English) cannot be improved by later records.
		if prefTypoFamily != "" && prefTypoStyle != "" {
			break
		}
	}

	// Decide winners with absolute precedence for typographic names
	// Prefer preferred variants when available
	if prefTypoFamily != "" {
		metadata.TypographicFamily = prefTypoFamily
	} else {
		metadata.TypographicFamily = typographicFamily
	}
	if prefTypoStyle != "" {
		metadata.TypographicStyle = prefTypoStyle
	} else {
		metadata.TypographicStyle = typographicStyle
	}

	if metadata.TypographicFamily != "" {
		metadata.FamilyName = metadata.TypographicFamily
	} else {
		// If we captured a preferred legacy, use it; else general legacy
		if prefLegacyFamily != "" {
			metadata.FamilyName = prefLegacyFamily
		} else {
			metadata.FamilyName = legacyFamily
		}
	}
	if metadata.TypographicStyle != "" {
		metadata.StyleName = metadata.TypographicStyle
	} else {
		if prefLegacyStyle != "" {
			metadata.StyleName = prefLegacyStyle
		} else {
			metadata.StyleName = legacyStyle
		}
	}

	// Fallback to filename parsing if we didn't get good names
	if metadata.FamilyName == "" || metadata.StyleName == "" {
		return nil, fmt.Errorf("insufficient name data in name table")
	}

	// Set full name if not found
	if metadata.FullName == "" {
		metadata.FullName = metadata.FamilyName + " " + metadata.StyleName
	}

	return metadata, nil
}

func decodeUTF16BEToString(b []byte, scratch *[]uint16) string {
	// UTF-16BE requires even length; ignore trailing byte if present.
	if len(b) < 2 {
		return ""
	}
	n := len(b) / 2
	if cap(*scratch) < n {
		*scratch = make([]uint16, n)
	} else {
		*scratch = (*scratch)[:n]
	}
	u16 := *scratch
	for i := 0; i < n; i++ {
		u16[i] = uint16(b[i*2])<<8 | uint16(b[i*2+1])
	}

	// Build string without allocating a []rune.
	out := make([]byte, 0, n*2)
	for i := 0; i < len(u16); i++ {
		r := rune(u16[i])
		// Handle surrogate pairs
		if utf16.IsSurrogate(r) && i+1 < len(u16) {
			r = utf16.DecodeRune(r, rune(u16[i+1]))
			i++
		}
		var tmp [utf8.UTFMax]byte
		k := utf8.EncodeRune(tmp[:], r)
		out = append(out, tmp[:k]...)
	}
	return string(out)
}

// parseFontNameImproved provides better font name parsing than the original
func parseFontNameImproved(filename string) (family, style string) {
	// Remove file extension
	name := strings.TrimSuffix(filename, filepath.Ext(filename))

	// Remove variation parameters
	if idx := strings.Index(name, "["); idx != -1 {
		name = name[:idx]
	}

	// Remove "webfont" suffix if present
	name = strings.TrimSuffix(name, "-webfont")

	// Handle common compressed name patterns
	// Insert spaces before capital letters that follow lowercase letters
	// This handles cases like "SourceCodePro" -> "Source Code Pro"
	expanded := regexp.MustCompile(`([a-z])([A-Z])`).ReplaceAllString(name, `$1 $2`)

	// For fonts with spaces in their names
	if strings.Contains(expanded, " ") {
		// Extract the base family name
		parts := strings.Split(expanded, " ")
		if len(parts) > 0 {
			family = parts[0]
			// The rest is the style
			if len(parts) > 1 {
				style = strings.Join(parts[1:], " ")
			} else {
				style = "Regular"
			}
			return family, style
		}
	}

	// For other fonts, split by hyphens
	parts := strings.Split(expanded, "-")
	if len(parts) == 1 {
		return parts[0], "Regular"
	}

	// If we have multiple parts, assume the last part is the style
	// and everything else is the family name
	family = strings.Join(parts[:len(parts)-1], "-")
	style = titleFirst(parts[len(parts)-1])
	return family, style
}

// titleFirst uppercases the first letter; leaves the rest unchanged (cases.NoLower).
func titleFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func installContext(opts *InstallFontOptions) context.Context {
	if opts != nil && opts.Context != nil {
		return opts.Context
	}
	return context.Background()
}
