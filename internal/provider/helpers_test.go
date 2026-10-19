package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("stringsToList", func() {
	ctx := context.Background()

	It("returns an empty list for a nil slice", func() {
		list, diags := stringsToList(ctx, nil)
		Expect(diags).To(BeEmpty())
		Expect(list.IsNull()).To(BeFalse())
		Expect(list.IsUnknown()).To(BeFalse())
		elems := list.Elements()
		Expect(elems).To(BeEmpty())
	})

	It("returns an empty list for an empty slice", func() {
		list, diags := stringsToList(ctx, []string{})
		Expect(diags).To(BeEmpty())
		elems := list.Elements()
		Expect(elems).To(BeEmpty())
	})

	It("returns a list with elements for a non-empty slice", func() {
		list, diags := stringsToList(ctx, []string{"a", "b", "c"})
		Expect(diags).To(BeEmpty())
		elems := list.Elements()
		Expect(elems).To(HaveLen(3))
		Expect(elems[0]).To(Equal(types.StringValue("a")))
		Expect(elems[1]).To(Equal(types.StringValue("b")))
		Expect(elems[2]).To(Equal(types.StringValue("c")))
	})

	It("preserves order", func() {
		in := []string{"z", "m", "a"}
		list, diags := stringsToList(ctx, in)
		Expect(diags).To(BeEmpty())
		var out []string
		Expect(list.ElementsAs(ctx, &out, false)).To(BeEmpty())
		Expect(out).To(Equal(in))
	})
})

var _ = Describe("listToStrings", func() {
	ctx := context.Background()

	It("returns nil for a null list", func() {
		list := types.ListNull(types.StringType)
		strs, diags := listToStrings(ctx, list)
		Expect(diags).To(BeEmpty())
		Expect(strs).To(BeNil())
	})

	It("returns nil for an unknown list", func() {
		list := types.ListUnknown(types.StringType)
		strs, diags := listToStrings(ctx, list)
		Expect(diags).To(BeEmpty())
		Expect(strs).To(BeNil())
	})

	It("returns an empty slice for an empty list", func() {
		list := types.ListValueMust(types.StringType, []attr.Value{})
		strs, diags := listToStrings(ctx, list)
		Expect(diags).To(BeEmpty())
		Expect(strs).To(BeEmpty())
	})

	It("returns the string values for a populated list", func() {
		list := types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("x"),
			types.StringValue("y"),
		})
		strs, diags := listToStrings(ctx, list)
		Expect(diags).To(BeEmpty())
		Expect(strs).To(Equal([]string{"x", "y"}))
	})

	It("round-trips through stringsToList", func() {
		in := []string{"foo", "bar", "baz"}
		list, _ := stringsToList(ctx, in)
		out, diags := listToStrings(ctx, list)
		Expect(diags).To(BeEmpty())
		Expect(out).To(Equal(in))
	})
})
