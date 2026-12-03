package cmdutils

import (
	"fmt"

	"fontget/internal/config"
	"fontget/internal/logging"
	"fontget/internal/output"
	"fontget/internal/platform"
)

// logError records an error in the global log file when logging is initialized.
// It checks the *logging.Logger pointer itself: a nil pointer stored in an
// interface would not compare equal to nil and would panic on use.
func logError(format string, args ...interface{}) {
	if l := logging.GetLogger(); l != nil {
		l.Error(format, args...)
	}
}

// EnsureManifestInitialized ensures the manifest exists with standardized error handling.
// This is used by all commands that require the font repository to be initialized.
func EnsureManifestInitialized() error {
	if err := config.EnsureManifestExists(); err != nil {
		logError("Failed to ensure manifest exists: %v", err)
		output.GetVerbose().Error("%v", err)
		output.GetDebug().Error("config.EnsureManifestExists() failed: %v", err)
		// Use %w to preserve error chain for error.Is() and errors.Unwrap()
		return fmt.Errorf("unable to load font repository: %w", err)
	}
	return nil
}

// CreateFontManager creates a font manager with standardized error handling.
// This is used by commands that need to interact with system fonts.
func CreateFontManager() (platform.FontManager, error) {
	fm, err := platform.NewFontManager()
	if err != nil {
		logError("Failed to create font manager: %v", err)
		output.GetVerbose().Error("%v", err)
		output.GetDebug().Error("platform.NewFontManager() failed: %v", err)
		// Use %w to preserve error chain for error.Is() and errors.Unwrap()
		return nil, fmt.Errorf("unable to access system fonts: %w", err)
	}
	return fm, nil
}
