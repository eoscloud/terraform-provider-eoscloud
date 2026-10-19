package paths

import (
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("path composition", func() {
	It("composes the directories under XDG_CONFIG_HOME", func() {
		root := GinkgoT().TempDir()
		GinkgoT().Setenv("XDG_CONFIG_HOME", root)

		dir, err := ConfigDir()
		Expect(err).NotTo(HaveOccurred())
		Expect(dir).To(Equal(filepath.Join(root, "eosctl")))

		tokens, err := TokenStoreDir()
		Expect(err).NotTo(HaveOccurred())
		Expect(tokens).To(Equal(filepath.Join(root, "eosctl", "tokens")))
	})
})

var _ = Describe("tokenStoreCandidates", func() {
	target := filepath.FromSlash("/cfg/eosctl/tokens")
	other := filepath.FromSlash("/other/eosctl/tokens")

	DescribeTable("filtering legacy directories",
		func(legacy, want []string) {
			Expect(tokenStoreCandidates(target, legacy)).To(Equal(want))
		},
		Entry("candidate equal to the target is dropped",
			[]string{target, other}, []string{other}),
		Entry("equality ignores redundant separators",
			[]string{filepath.FromSlash("/cfg//eosctl/./tokens")}, []string(nil)),
		Entry("distinct candidates keep their order",
			[]string{other, filepath.FromSlash("/third/tokens")},
			[]string{other, filepath.FromSlash("/third/tokens")}),
	)
})
