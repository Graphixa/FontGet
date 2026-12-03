package cmdutils

import (
	"fontget/internal/output"
	"fontget/internal/repo"
)

// MatchInstalledFontsToRepository matches installed fonts to repository entries.
// This is reusable for list and export commands.
//
// isCriticalSystemFont is a function that checks if a font is a critical system font.
//
// NOTE: This function is tested via integration tests (see cmd/integration_test.go)
// because it depends on package-level repo functions that are difficult to mock.
func MatchInstalledFontsToRepository(familyNames []string, isCriticalSystemFont func(string) bool) (map[string]*repo.InstalledFontMatch, error) {
	output.GetVerbose().Info("Matching installed fonts to repository...")
	output.GetDebug().State("Total installed font families to match: %d", len(familyNames))
	output.GetDebug().State("Calling repo.MatchAllInstalledFonts(familyCount=%d)", len(familyNames))
	matches, err := repo.MatchAllInstalledFonts(familyNames, isCriticalSystemFont)
	if err != nil {
		logError("Failed to match fonts to repository: %v", err)
		output.GetVerbose().Error("%v", err)
		output.GetDebug().Error("repo.MatchAllInstalledFonts() failed: %v", err)
		return nil, err
	}
	output.GetVerbose().Info("Matched %d font families to repository entries", len(matches))
	return matches, nil
}
