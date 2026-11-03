package provider

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// checkValidator is a validator.String backed by a plain check function.
// Null and unknown values are skipped, as the framework validators do.
type checkValidator struct {
	description string
	check       func(string) error
}

var _ validator.String = checkValidator{}

func (v checkValidator) Description(_ context.Context) string { return v.description }

func (v checkValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v checkValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if err := v.check(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value", err.Error())
	}
}

func checkIP(s string) error {
	if _, err := netip.ParseAddr(s); err != nil {
		return fmt.Errorf("%q is not a valid IP address", s)
	}
	return nil
}

func checkCIDR(s string) error {
	if _, err := netip.ParsePrefix(s); err != nil {
		return fmt.Errorf("%q is not a valid CIDR prefix (e.g. 10.0.0.0/24)", s)
	}
	return nil
}

func checkIPOrCIDR(s string) error {
	if strings.Contains(s, "/") {
		return checkCIDR(s)
	}
	return checkIP(s)
}

// checkIDRef accepts "<prefix><id>" with a non-empty id.
func checkIDRef(s, prefix string) bool {
	return strings.HasPrefix(s, prefix) && len(s) > len(prefix) && !strings.ContainsAny(s, " \t\r\n")
}

func checkACLSelector(s string) error {
	if checkIDRef(s, selectorVMPrefix) || checkIDRef(s, selectorGroupPrefix) {
		return nil
	}
	if strings.HasPrefix(s, selectorVMPrefix) || strings.HasPrefix(s, selectorGroupPrefix) {
		return fmt.Errorf("%q has an empty or malformed id after the %q/%q prefix", s, selectorVMPrefix, selectorGroupPrefix)
	}
	if err := checkIPOrCIDR(s); err != nil {
		return fmt.Errorf("%q is not a valid selector: expected an IP address, a CIDR prefix, \"@<id>\" or \"+<id>\"", s)
	}
	return nil
}

func checkPortForwardTarget(s string) error {
	if checkIDRef(s, selectorVMPrefix) {
		return nil
	}
	if strings.HasPrefix(s, selectorVMPrefix) {
		return fmt.Errorf("%q has an empty or malformed id after the %q prefix", s, selectorVMPrefix)
	}
	if err := checkIP(s); err != nil {
		return fmt.Errorf("%q is not a valid target: expected an IP address or \"@<id>\"", s)
	}
	return nil
}

func checkRFC3339(s string) error {
	if _, err := time.Parse(time.RFC3339, s); err != nil {
		return fmt.Errorf("%q is not a valid RFC3339 timestamp (e.g. 2030-01-02T15:04:05Z)", s)
	}
	return nil
}

// checkDomain requires a bare, dot-separated hostname: RFC 1123 labels, no
// scheme, port, path, userinfo or whitespace.
func checkDomain(s string) error {
	if s == "" || len(s) > 253 {
		return fmt.Errorf("domain must be 1-253 characters, got %d", len(s))
	}
	if !strings.Contains(s, ".") {
		return fmt.Errorf("domain %q must contain at least one dot (e.g. eoscloud.io)", s)
	}
	for _, label := range strings.Split(s, ".") {
		if err := checkDomainLabel(label); err != nil {
			return fmt.Errorf("domain %q must be a bare hostname without scheme, port, path or userinfo: %w", s, err)
		}
	}
	return nil
}

func checkDomainLabel(l string) error {
	if l == "" || len(l) > 63 {
		return fmt.Errorf("label %q must be 1-63 characters", l)
	}
	if l[0] == '-' || l[len(l)-1] == '-' {
		return fmt.Errorf("label %q must not start or end with a hyphen", l)
	}
	for _, c := range l {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
		if !ok {
			return fmt.Errorf("label %q contains invalid character %q", l, c)
		}
	}
	return nil
}

func ipValidator() validator.String {
	return checkValidator{"value must be an IP address", checkIP}
}

func cidrValidator() validator.String {
	return checkValidator{"value must be a CIDR prefix", checkCIDR}
}

func aclSelectorValidator() validator.String {
	return checkValidator{"value must be an IP address, a CIDR prefix, \"@<id>\" or \"+<id>\"", checkACLSelector}
}

func portForwardTargetValidator() validator.String {
	return checkValidator{"value must be an IP address or \"@<id>\"", checkPortForwardTarget}
}

func rfc3339Validator() validator.String {
	return checkValidator{"value must be an RFC3339 timestamp", checkRFC3339}
}

func domainValidator() validator.String {
	return checkValidator{"value must be a bare hostname such as eoscloud.io", checkDomain}
}
