package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.eoscloud.io/go-eoscloud/eoscloud/common/model"
)

const (
	defaultPollInterval = 5 * time.Second
	defaultTimeout      = 30 * time.Minute
)

// overridePollInterval, when non-zero, replaces defaultPollInterval in waitForStatus.
// Used in tests only to speed up polling.
var overridePollInterval time.Duration

// waitForStatus polls getStatus until the resource reaches targetStatus.
func waitForStatus(
	ctx context.Context,
	id string,
	getStatus func(ctx context.Context, id string) (status string, exists bool, err error),
	targetStatus string,
) error {
	interval := defaultPollInterval
	if overridePollInterval > 0 {
		interval = overridePollInterval
	}
	return waitForStatusWith(ctx, id, getStatus, targetStatus, interval, defaultTimeout)
}

//nolint:gocognit // existing complexity, also flagged by SonarQube (go:S3776); refactor separately
func waitForStatusWith(
	ctx context.Context,
	id string,
	getStatus func(ctx context.Context, id string) (status string, exists bool, err error),
	targetStatus string,
	pollInterval time.Duration,
	timeout time.Duration,
) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for %s to reach status %q: %w", id, targetStatus, ctx.Err())
		case <-ticker.C:
			status, exists, err := getStatus(ctx, id)
			if err != nil {
				return fmt.Errorf("error polling %s: %w", id, err)
			}
			if !exists {
				if targetStatus == "deleted" {
					return nil
				}
				return fmt.Errorf("resource %s disappeared while waiting for status %q", id, targetStatus)
			}
			if status == targetStatus {
				return nil
			}
		}
	}
}

// isNotFound returns true when err is an API not-found error.
// The legacy format uses Type=="not_found". The RFC 7807 format uses a URI Type
// and signals not-found via per-message Kind values ending in ".notFound".
func isNotFound(err error) bool {
	var apiErr *model.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.Type == "not_found" {
		return true
	}
	for _, msg := range apiErr.Errors {
		if strings.HasSuffix(msg.Kind, ".notFound") {
			return true
		}
	}
	return false
}

// isTransientVMNotReady returns true when err signals that an attach/detach
// call was rejected because a VM involved in the operation is transitioning.
// This races with concurrent attachment mutations on the same VM (e.g.
// parallel destroy of a public IP and volume attachment) and is safe to retry
// once the VM settles. The API reports the condition via two related kinds:
// `.attachedVmNotReady` (the resource currently has a VM that isn't ready) and
// `.targetVmNotReady` (the VM named by the request isn't ready).
func isTransientVMNotReady(err error) bool {
	var apiErr *model.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	for _, msg := range apiErr.Errors {
		if strings.HasSuffix(msg.Kind, ".attachedVmNotReady") ||
			strings.HasSuffix(msg.Kind, ".targetVmNotReady") {
			return true
		}
	}
	return false
}

// retryOnTransientVMNotReady invokes call and, if it fails with a transient
// "VM not ready" error, polls with the standard interval until the call
// succeeds or the default timeout elapses.
func retryOnTransientVMNotReady(ctx context.Context, call func(context.Context) error) error {
	interval := defaultPollInterval
	if overridePollInterval > 0 {
		interval = overridePollInterval
	}
	return retryOnTransientVMNotReadyWith(ctx, call, interval, defaultTimeout)
}

func retryOnTransientVMNotReadyWith(
	ctx context.Context,
	call func(context.Context) error,
	pollInterval time.Duration,
	timeout time.Duration,
) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		err := call(ctx)
		if err == nil || !isTransientVMNotReady(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for VM to become ready: %w", ctx.Err())
		case <-time.After(pollInterval):
		}
	}
}
