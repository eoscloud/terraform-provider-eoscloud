package paths

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// DirMode and FileMode keep the token store private to its owner: the files
	// below it hold OAuth2 access and refresh tokens.
	DirMode  fs.FileMode = 0o700
	FileMode fs.FileMode = 0o600
)

// MigrateLegacyPaths moves an orphaned token directory from its pre-XDG
// location to the XDG one. It is effectively a one-shot: after a successful
// move the legacy path no longer exists, so subsequent runs cost only a few
// os.Lstat calls.
//
// Warnings and notices go to warn. Nothing here is fatal: a migration that
// cannot complete leaves the legacy files untouched and in use.
//
// eosctl performs the same migration; whichever tool runs first wins and the
// other finds nothing to do.
func MigrateLegacyPaths(warn io.Writer) {
	migrateTokenStore(warn)
}

func migrateTokenStore(warn io.Writer) {
	target, err := TokenStoreDir()
	if err != nil {
		return
	}

	// Checked once here rather than per candidate, so an already-migrated
	// install does not warn about every stale candidate it still has on disk.
	if exists(target) {
		return
	}

	for _, legacy := range tokenStoreCandidates(target, legacyTokenStoreDirs()) {
		if migrate(warn, "token store", legacy, target) {
			hardenTokenStore(target)
			return
		}
	}
}

// tokenStoreCandidates returns the legacy directories worth migrating to
// target, dropping any that resolve to target itself. On linux without
// XDG_CONFIG_HOME the newest candidate is the target, and renaming it onto
// itself would destroy the tokens.
func tokenStoreCandidates(target string, legacy []string) []string {
	var candidates []string
	for _, dir := range legacy {
		if filepath.Clean(dir) != filepath.Clean(target) {
			candidates = append(candidates, dir)
		}
	}
	return candidates
}

// hardenTokenStore tightens the permissions of a migrated token store. The
// files carry whatever mode the legacy layout gave them, which predates this
// tightening and may be world-readable.
func hardenTokenStore(dir string) {
	_ = os.Chmod(dir, DirMode) //nolint:gosec // G302 expects a file mode; a directory needs the execute bit, and DirMode is owner-only

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() {
			_ = os.Chmod(filepath.Join(dir, entry.Name()), FileMode)
		}
	}
}

// migrate moves src to dst when src exists and dst does not, reporting to warn
// what it did. It returns whether the move happened.
func migrate(warn io.Writer, label, src, dst string) bool {
	if !exists(src) {
		return false
	}

	if exists(dst) {
		_, _ = fmt.Fprintf(warn,
			"warning: legacy %s %s is ignored because %s already exists — remove the legacy path to silence this warning\n",
			label, src, dst,
		)
		return false
	}

	if err := move(src, dst); err != nil {
		_, _ = fmt.Fprintf(warn,
			"warning: failed to migrate %s from %s to %s: %v\n",
			label, src, dst, err,
		)
		return false
	}

	// Succeeds only once the legacy directory is empty, which is the intent: a
	// directory still holding other files is left alone for the user to review.
	_ = os.Remove(filepath.Dir(src))

	_, _ = fmt.Fprintf(warn, "notice: moved %s from %s to %s\n", label, src, dst)
	return true
}

func move(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), DirMode); err != nil {
		return err
	}

	if err := os.Rename(src, dst); err == nil {
		return nil
	}

	// Rename cannot cross filesystems, which happens when $HOME and
	// $XDG_CONFIG_HOME sit on different mounts. Copying covers that as well as
	// any other rename failure; if the copy fails too, the caller reports it.
	if err := copyPath(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

// copyPath duplicates src at dst, which must not already exist.
func copyPath(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}

	if info.IsDir() {
		return os.CopyFS(dst, os.DirFS(src))
	}

	// Token files are a few hundred bytes; a streaming copy buys nothing.
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, FileMode) //nolint:gosec // copies token files between our own config directories
}

// exists reports whether path is present, using Lstat so that a dangling
// symlink counts as present and is never silently replaced.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
