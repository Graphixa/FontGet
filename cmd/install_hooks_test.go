package cmd

import "testing"

// setInstallTestHooks sets the install failure injector for the duration of one test.
func setInstallTestHooks(t *testing.T, tc *installTestControl) {
	t.Helper()
	prev := installTestHooks
	installTestHooks = tc
	t.Cleanup(func() { installTestHooks = prev })
}
