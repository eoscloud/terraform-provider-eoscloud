// Package paths resolves the provider's on-disk locations from the XDG base
// directories and migrates them from the layout used before XDG conformance.
//
// The layout is shared with eosctl: the provider consumes the device-flow token
// cached by `eosctl login` (and eoscloud-mcp), so both must agree on where that
// token lives.
package paths

import (
	"os"
	"path/filepath"

	"go.eoscloud.io/terraform-provider-eoscloud/internal/xdg"
)

const (
	// appDirName is fixed rather than derived from the binary name: eosctl and
	// eosctl-dev have always shared one configuration, and this matches
	// go-eoscloud's own defaultConfigDirName.
	appDirName = "eosctl"

	// tokenStoreDirName is the directory below the config directory holding
	// per-service token files.
	tokenStoreDirName = "tokens"

	// legacyAppDirName is the dot-directory used before XDG conformance.
	legacyAppDirName = ".eosctl"
)

// ConfigDir returns the directory holding the user's writable configuration.
func ConfigDir() (string, error) {
	home, err := xdg.ConfigHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, appDirName), nil
}

// TokenStoreDir returns the directory used for file-based token storage when
// the OS keyring is unavailable.
//
// This intentionally overrides auth.DefaultTokenStoreDir, which resolves via
// os.UserConfigDir and would place tokens under ~/Library/Application Support
// on darwin while eosctl keeps its configuration in ~/.config. Resolving it the
// same way eosctl does means one documented location per platform.
func TokenStoreDir() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, tokenStoreDirName), nil
}

// legacyTokenStoreDirs returns the token directories used by earlier releases,
// newest first.
//
// go-eoscloud has moved its default once already: it was
// <UserConfigDir>/.eosctl/tokens before v0.0.0-20260827082908-cc09b3663eca and
// <UserConfigDir>/eosctl/tokens after. Both are candidates, because an eosctl
// build carrying that bump but not XDG conformance writes to the latter. The
// provider's own pre-XDG default was ~/.eosctl/tokens, which differs from both
// on darwin and windows, so it is a third candidate. On linux without
// XDG_CONFIG_HOME the newest candidate is also the current target, so callers
// must skip candidates equal to it.
func legacyTokenStoreDirs() []string {
	var dirs []string

	if dir, err := os.UserConfigDir(); err == nil {
		dirs = append(dirs,
			filepath.Join(dir, appDirName, tokenStoreDirName),
			filepath.Join(dir, legacyAppDirName, tokenStoreDirName),
		)
	}

	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, legacyAppDirName, tokenStoreDirName))
	}

	return dirs
}
