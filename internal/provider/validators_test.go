package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func validateString(v validator.String, val types.String) bool {
	req := validator.StringRequest{Path: path.Root("x"), ConfigValue: val}
	resp := &validator.StringResponse{}
	v.ValidateString(context.Background(), req, resp)
	return !resp.Diagnostics.HasError()
}

var _ = Describe("custom validators", func() {
	check := func(v validator.String, valid, invalid []string) {
		for _, s := range valid {
			Expect(validateString(v, types.StringValue(s))).To(BeTrue(), "expected %q valid", s)
		}
		for _, s := range invalid {
			Expect(validateString(v, types.StringValue(s))).To(BeFalse(), "expected %q invalid", s)
		}
		Expect(validateString(v, types.StringNull())).To(BeTrue())
		Expect(validateString(v, types.StringUnknown())).To(BeTrue())
	}

	It("validates IP addresses", func() {
		check(ipValidator(), []string{"10.0.0.1", "::1", "2001:db8::1"}, []string{"", "10.0.0.0/24", "300.1.1.1", "host"})
	})
	It("validates CIDR prefixes", func() {
		check(cidrValidator(), []string{"10.0.0.0/24", "2001:db8::/32", "0.0.0.0/0"}, []string{"", "10.0.0.1", "10.0.0.0/33", "x/24"})
	})
	It("validates ACL selectors", func() {
		check(aclSelectorValidator(),
			[]string{"0.0.0.0/0", "10.0.0.1", "::/0", "@vm-1", "+grp-1"},
			[]string{"", "@", "+", "foo", "10.0.0.0/99", "@a b"})
	})
	It("validates port forward targets", func() {
		check(portForwardTargetValidator(), []string{"10.0.0.10", "@vm-1"}, []string{"", "@", "+grp", "10.0.0.0/24", "foo"})
	})
	It("validates RFC3339 timestamps", func() {
		check(rfc3339Validator(), []string{"2030-01-02T15:04:05Z", "2030-01-02T15:04:05+02:00"}, []string{"", "2030-01-02", "tomorrow"})
	})
	It("validates domains", func() {
		check(domainValidator(),
			[]string{"eoscloud.io", "EosCloud.IO", "a-b.example.co.uk"},
			[]string{"", "localhost", "https://eoscloud.io", "eoscloud.io:8443", "eoscloud.io/path", "user@eoscloud.io",
				"eos cloud.io", "-a.io", "a-.io", "a..io", "eoscloud.io.evil.com/x", "ex_ample.com"})
	})
})
