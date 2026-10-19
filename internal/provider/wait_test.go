package provider

import (
	"context"
	"errors"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.eoscloud.io/go-eoscloud/eoscloud/common/model"
)

var _ = Describe("waitForStatusWith", func() {
	const fast = time.Millisecond
	const shortTimeout = 200 * time.Millisecond

	It("returns nil when status matches on the first poll", func() {
		calls := 0
		err := waitForStatusWith(context.Background(), "res-1",
			func(_ context.Context, _ string) (string, bool, error) {
				calls++
				return "ready", true, nil
			},
			"ready", fast, shortTimeout,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(calls).To(Equal(1))
	})

	It("polls until status matches", func() {
		statuses := []string{"creating", "creating", "ready"}
		idx := 0
		err := waitForStatusWith(context.Background(), "res-2",
			func(_ context.Context, _ string) (string, bool, error) {
				s := statuses[idx]
				idx++
				return s, true, nil
			},
			"ready", fast, shortTimeout,
		)
		Expect(err).NotTo(HaveOccurred())
		Expect(idx).To(Equal(3))
	})

	It("returns error when getStatus returns an error", func() {
		sentinel := errors.New("api failure")
		err := waitForStatusWith(context.Background(), "res-3",
			func(_ context.Context, _ string) (string, bool, error) {
				return "", false, sentinel
			},
			"ready", fast, shortTimeout,
		)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("api failure"))
	})

	It("returns nil when resource disappears and targetStatus is 'deleted'", func() {
		err := waitForStatusWith(context.Background(), "res-4",
			func(_ context.Context, _ string) (string, bool, error) {
				return "", false, nil
			},
			"deleted", fast, shortTimeout,
		)
		Expect(err).NotTo(HaveOccurred())
	})

	It("returns error when resource disappears waiting for non-deleted status", func() {
		err := waitForStatusWith(context.Background(), "res-5",
			func(_ context.Context, _ string) (string, bool, error) {
				return "", false, nil
			},
			"ready", fast, shortTimeout,
		)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("disappeared"))
	})

	It("returns a timeout error when context expires", func() {
		err := waitForStatusWith(context.Background(), "res-6",
			func(_ context.Context, _ string) (string, bool, error) {
				return "creating", true, nil
			},
			"ready", fast, 10*time.Millisecond,
		)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("timeout"))
	})

	It("wraps the resource id in the error message", func() {
		err := waitForStatusWith(context.Background(), "my-resource-id",
			func(_ context.Context, _ string) (string, bool, error) {
				return "", false, fmt.Errorf("boom")
			},
			"ready", fast, shortTimeout,
		)
		Expect(err.Error()).To(ContainSubstring("my-resource-id"))
	})
})

var _ = Describe("isNotFound", func() {
	It("returns true for an APIError with type 'not_found'", func() {
		err := &model.APIError{Type: "not_found"}
		Expect(isNotFound(err)).To(BeTrue())
	})

	It("returns false for an APIError with a different type", func() {
		err := &model.APIError{Type: "validation_error"}
		Expect(isNotFound(err)).To(BeFalse())
	})

	It("returns false for a plain error", func() {
		Expect(isNotFound(errors.New("some error"))).To(BeFalse())
	})

	It("returns false for nil", func() {
		Expect(isNotFound(nil)).To(BeFalse())
	})

	It("returns true for a wrapped not_found APIError", func() {
		wrapped := fmt.Errorf("wrapped: %w", &model.APIError{Type: "not_found"})
		Expect(isNotFound(wrapped)).To(BeTrue())
	})

	It("returns true for RFC 7807 APIError with a .notFound Kind", func() {
		err := &model.APIError{
			Type: "https://spec.example.com/errors",
			Errors: []model.APIErrorMessage{
				{Kind: "compute.volumes.errors.notFound"},
			},
		}
		Expect(isNotFound(err)).To(BeTrue())
	})

	It("returns false for RFC 7807 APIError with a non-notFound Kind", func() {
		err := &model.APIError{
			Type: "https://spec.example.com/errors",
			Errors: []model.APIErrorMessage{
				{Kind: "compute.volumes.errors.invalid"},
			},
		}
		Expect(isNotFound(err)).To(BeFalse())
	})
})
