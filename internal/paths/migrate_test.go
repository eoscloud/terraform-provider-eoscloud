package paths

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// setupHome points the legacy locations (derived from $HOME and
// os.UserConfigDir) and the XDG target (from $XDG_CONFIG_HOME) at two separate
// fresh directories, so a migration between them is observable.
func setupHome() (home, configHome string) {
	GinkgoHelper()

	home = GinkgoT().TempDir()
	configHome = filepath.Join(GinkgoT().TempDir(), "xdg")

	GinkgoT().Setenv("HOME", home)
	GinkgoT().Setenv("USERPROFILE", home) // os.UserHomeDir on windows
	GinkgoT().Setenv("XDG_CONFIG_HOME", configHome)

	return home, configHome
}

func writeFileAt(path, content string) {
	GinkgoHelper()

	Expect(os.MkdirAll(filepath.Dir(path), 0o755)).To(Succeed())
	Expect(os.WriteFile(path, []byte(content), 0o644)).To(Succeed())
}

func readFileAt(path string) string {
	GinkgoHelper()

	data, err := os.ReadFile(path)
	Expect(err).NotTo(HaveOccurred())
	return string(data)
}

func expectAbsent(path string) {
	GinkgoHelper()

	_, err := os.Lstat(path)
	Expect(err).To(MatchError(fs.ErrNotExist))
}

func expectMode(path string, want fs.FileMode) {
	GinkgoHelper()

	if runtime.GOOS == "windows" {
		return // windows does not carry unix permission bits
	}

	info, err := os.Stat(path)
	Expect(err).NotTo(HaveOccurred())
	Expect(info.Mode().Perm()).To(Equal(want))
}

var _ = Describe("MigrateLegacyPaths", func() {
	// tokenStoreDir and the candidate list are resolved from the environment
	// setupHome installs, so both are read inside the specs.
	target := func() string {
		GinkgoHelper()

		dir, err := TokenStoreDir()
		Expect(err).NotTo(HaveOccurred())
		return dir
	}

	It("moves a legacy token store to the XDG location", func() {
		setupHome()

		candidates := tokenStoreCandidates(target(), legacyTokenStoreDirs())
		Expect(candidates).NotTo(BeEmpty())
		legacy := candidates[len(candidates)-1]
		writeFileAt(filepath.Join(legacy, "eosctl-device"), `{"access_token":"x"}`)

		var buf bytes.Buffer
		MigrateLegacyPaths(&buf)

		Expect(readFileAt(filepath.Join(target(), "eosctl-device"))).To(Equal(`{"access_token":"x"}`))
		expectAbsent(legacy)
		expectMode(target(), DirMode)

		// The legacy layout may have left the token world-readable.
		expectMode(filepath.Join(target(), "eosctl-device"), FileMode)

		Expect(buf.String()).To(ContainSubstring("moved token store"))
	})

	// ~/.eosctl/tokens was the provider's own default before XDG conformance,
	// and is not one of the directories eosctl ever wrote to on darwin or
	// windows, so it must be migrated as well.
	It("moves the provider's own pre-XDG token store at ~/.eosctl/tokens", func() {
		home, _ := setupHome()

		legacy := filepath.Join(home, ".eosctl", "tokens")
		Expect(tokenStoreCandidates(target(), legacyTokenStoreDirs())).To(ContainElement(legacy))
		writeFileAt(filepath.Join(legacy, "eosctl-device"), `{"access_token":"home"}`)

		var buf bytes.Buffer
		MigrateLegacyPaths(&buf)

		Expect(readFileAt(filepath.Join(target(), "eosctl-device"))).To(Equal(`{"access_token":"home"}`))
		expectAbsent(legacy)

		// The emptied legacy directory is cleaned up rather than left behind.
		expectAbsent(filepath.Join(home, ".eosctl"))
	})

	It("prefers the newest legacy candidate when several exist", func() {
		setupHome()

		candidates := tokenStoreCandidates(target(), legacyTokenStoreDirs())
		Expect(len(candidates)).To(BeNumerically(">=", 2))
		writeFileAt(filepath.Join(candidates[0], "eosctl-device"), `{"access_token":"newest"}`)
		writeFileAt(filepath.Join(candidates[len(candidates)-1], "eosctl-device"), `{"access_token":"oldest"}`)

		var buf bytes.Buffer
		MigrateLegacyPaths(&buf)

		Expect(readFileAt(filepath.Join(target(), "eosctl-device"))).To(Equal(`{"access_token":"newest"}`))
	})

	// A candidate that resolves to the target must be left alone: renaming it
	// onto itself would destroy the tokens.
	It("leaves a token store already at the target alone", func() {
		setupHome()

		writeFileAt(filepath.Join(target(), "eosctl-device"), `{"access_token":"keep"}`)

		var buf bytes.Buffer
		MigrateLegacyPaths(&buf)

		Expect(readFileAt(filepath.Join(target(), "eosctl-device"))).To(Equal(`{"access_token":"keep"}`))
		Expect(buf.Len()).To(BeZero())
	})

	// The pre-XDG code created its directory on every invocation. Migration must
	// not reintroduce that: a run with nothing to migrate touches no disk.
	It("creates nothing when there is no legacy state", func() {
		_, configHome := setupHome()

		var buf bytes.Buffer
		MigrateLegacyPaths(&buf)

		expectAbsent(configHome)
		Expect(buf.Len()).To(BeZero())
	})

	It("reports and skips a failed migration without touching the legacy store", func() {
		setupHome()

		candidates := tokenStoreCandidates(target(), legacyTokenStoreDirs())
		Expect(candidates).NotTo(BeEmpty())
		legacy := candidates[len(candidates)-1]
		writeFileAt(filepath.Join(legacy, "eosctl-device"), `{"access_token":"x"}`)

		// A regular file where the target's parent directory must go makes
		// MkdirAll — and therefore the move — fail.
		writeFileAt(filepath.Dir(target()), "not a directory")

		var buf bytes.Buffer
		MigrateLegacyPaths(&buf)

		Expect(buf.String()).To(ContainSubstring("failed to migrate token store"))
		Expect(readFileAt(filepath.Join(legacy, "eosctl-device"))).To(Equal(`{"access_token":"x"}`))
	})
})

var _ = Describe("migrate", func() {
	It("keeps an existing destination and warns instead of overwriting it", func() {
		root := GinkgoT().TempDir()
		src := filepath.Join(root, "legacy", "token")
		dst := filepath.Join(root, "current", "token")
		writeFileAt(src, "legacy")
		writeFileAt(dst, "current")

		var buf bytes.Buffer
		Expect(migrate(&buf, "token store", src, dst)).To(BeFalse())

		Expect(readFileAt(dst)).To(Equal("current"))
		Expect(readFileAt(src)).To(Equal("legacy"))
		Expect(buf.String()).To(ContainSubstring("is ignored because"))
	})

	It("does nothing when the source is absent", func() {
		root := GinkgoT().TempDir()

		var buf bytes.Buffer
		Expect(migrate(&buf, "token store", filepath.Join(root, "missing"), filepath.Join(root, "dst"))).To(BeFalse())
		Expect(buf.Len()).To(BeZero())
	})

	// A directory that still holds unrelated files is left for the user to
	// review rather than removed along with the migrated entry.
	It("keeps a non-empty legacy directory after moving its token store", func() {
		root := GinkgoT().TempDir()
		legacyDir := filepath.Join(root, ".eosctl")
		writeFileAt(filepath.Join(legacyDir, "tokens", "eosctl-device"), "x")
		writeFileAt(filepath.Join(legacyDir, "config.yaml"), "basedomain: eoscloud.dev\n")

		dst := filepath.Join(root, "xdg", "eosctl", "tokens")

		var buf bytes.Buffer
		Expect(migrate(&buf, "token store", filepath.Join(legacyDir, "tokens"), dst)).To(BeTrue())

		Expect(readFileAt(filepath.Join(dst, "eosctl-device"))).To(Equal("x"))
		Expect(readFileAt(filepath.Join(legacyDir, "config.yaml"))).To(Equal("basedomain: eoscloud.dev\n"))
	})
})

var _ = Describe("copyPath", func() {
	// os.Rename cannot cross filesystems; copyPath is the fallback and must
	// reproduce both a directory tree and a single file.
	It("copies a directory tree", func() {
		root := GinkgoT().TempDir()
		src := filepath.Join(root, "src")
		writeFileAt(filepath.Join(src, "eosctl-device"), "token")

		dst := filepath.Join(root, "dst")
		Expect(copyPath(src, dst)).To(Succeed())
		Expect(readFileAt(filepath.Join(dst, "eosctl-device"))).To(Equal("token"))
	})

	It("copies a single file with the tightened mode", func() {
		root := GinkgoT().TempDir()
		src := filepath.Join(root, "src", "token")
		writeFileAt(src, "token")

		dst := filepath.Join(root, "dst", "token")
		Expect(os.MkdirAll(filepath.Dir(dst), DirMode)).To(Succeed())
		Expect(copyPath(src, dst)).To(Succeed())

		Expect(readFileAt(dst)).To(Equal("token"))
		expectMode(dst, FileMode)
	})

	It("reports a missing source", func() {
		root := GinkgoT().TempDir()

		err := copyPath(filepath.Join(root, "missing"), filepath.Join(root, "dst"))
		Expect(errors.Is(err, fs.ErrNotExist)).To(BeTrue())
	})
})
