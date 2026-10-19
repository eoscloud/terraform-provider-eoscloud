// Package xdg resolves base directories following the XDG Base Directory
// Specification.
//
// This deliberately does not use os.UserConfigDir, which returns platform
// native locations on darwin and windows and ignores XDG_CONFIG_HOME there.
// The provider honors the XDG variables on every platform, matching eosctl, so
// that a single documented layout applies everywhere and both tools resolve the
// same directory.
//
// Only ConfigHome is provided. eosctl additionally resolves $XDG_CONFIG_DIRS to
// search the read-only system directories for its config file; the provider has
// no config file of its own — it is configured through Terraform — so it has
// nothing to search for there.
package xdg

import (
	"os"
	"path/filepath"
)

const envConfigHome = "XDG_CONFIG_HOME"

// ConfigHome returns $XDG_CONFIG_HOME, falling back to ~/.config when it is
// unset, empty, or relative.
func ConfigHome() (string, error) {
	return configHome(os.Getenv, os.UserHomeDir)
}

// configHome takes its environment and home lookups as parameters so tests can
// exercise it without mutating the process.
func configHome(getenv func(string) string, home func() (string, error)) (string, error) {
	// The spec requires a relative base directory to be ignored rather than
	// resolved against the working directory. filepath.IsAbs also rejects the
	// empty string, which covers the unset case.
	if dir := getenv(envConfigHome); filepath.IsAbs(dir) {
		return dir, nil
	}

	dir, err := home()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".config"), nil
}
