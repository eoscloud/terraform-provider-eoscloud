package xdg

import (
	"errors"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// env builds a getenv stub from a map, so tests never mutate the process.
func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func homeOK(dir string) func() (string, error) {
	return func() (string, error) { return dir, nil }
}

func homeErr(err error) func() (string, error) {
	return func() (string, error) { return "", err }
}

var _ = Describe("configHome", func() {
	home := filepath.FromSlash("/home/tester")
	absolute := filepath.FromSlash("/custom/config")

	DescribeTable("resolving XDG_CONFIG_HOME",
		func(set, want string) {
			got, err := configHome(env(map[string]string{envConfigHome: set}), homeOK(home))
			Expect(err).NotTo(HaveOccurred())
			Expect(got).To(Equal(want))
		},
		Entry("unset falls back to ~/.config", "", filepath.Join(home, ".config")),
		Entry("absolute path is used verbatim", absolute, absolute),
		// The spec requires relative base directories to be ignored rather than
		// resolved against the working directory.
		Entry("relative path is ignored", filepath.FromSlash("relative/config"), filepath.Join(home, ".config")),
	)

	It("propagates the error when the home directory is unavailable and XDG_CONFIG_HOME is unset", func() {
		sentinel := errors.New("no home")

		_, err := configHome(env(nil), homeErr(sentinel))
		Expect(err).To(MatchError(sentinel))
	})

	// XDG_CONFIG_HOME is authoritative on its own and does not depend on $HOME,
	// so an unresolvable home must not mask it.
	It("prefers XDG_CONFIG_HOME when the home directory is unavailable", func() {
		got, err := configHome(
			env(map[string]string{envConfigHome: absolute}),
			homeErr(errors.New("no home")),
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(absolute))
	})
})
