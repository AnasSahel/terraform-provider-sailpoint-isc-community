// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package entitlement

import (
	"context"
	"time"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// GET /entitlements/v1/{id} is eventually consistent: right after a PATCH it can
// still return the entitlement as it was before (older `modified`, old owner,
// stale source name). If the provider stored the PATCH response, the next
// refresh would read that older copy and plan the change again (issue #221).
// After a PATCH, the provider waits until GET shows the patched version.
var (
	readAfterWriteTimeout  = 2 * time.Minute
	readAfterWriteInterval = 2 * time.Second
	readAfterWriteMaxDelay = 10 * time.Second
)

// waitForPatchedRead polls GET until it returns the version the PATCH produced,
// and returns that GET result. caughtUp is false when GET did not catch up
// before the timeout; the caller then falls back to the PATCH response.
func (r *entitlementResource) waitForPatchedRead(ctx context.Context, id string, patched *client.EntitlementAPI) (got *client.EntitlementAPI, caughtUp bool, err error) {
	target, ok := parseModified(patched)
	if !ok {
		// Without a PATCH timestamp there is nothing to wait for: read once.
		got, err = r.client.GetEntitlement(ctx, id)
		return got, err == nil, err
	}

	deadline := time.Now().Add(readAfterWriteTimeout)
	delay := readAfterWriteInterval
	for attempt := 1; ; attempt++ {
		got, err = r.client.GetEntitlement(ctx, id)
		if err != nil {
			return nil, false, err
		}
		if readModified, ok := parseModified(got); !ok || !readModified.Before(target) {
			tflog.Debug(ctx, "Entitlement read caught up with the patch", map[string]any{"id": id, "attempts": attempt})
			return got, true, nil
		}
		if time.Now().Add(delay).After(deadline) {
			tflog.Warn(ctx, "Entitlement read did not catch up with the patch", map[string]any{"id": id, "attempts": attempt})
			return got, false, nil
		}
		tflog.Debug(ctx, "Entitlement read is behind the patch, waiting", map[string]any{
			"id": id, "attempt": attempt, "delay": delay.String(),
		})
		select {
		case <-ctx.Done():
			return nil, false, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, readAfterWriteMaxDelay)
	}
}

// parseModified returns the entitlement's `modified` time, truncated to the
// millisecond: GET returns milliseconds while PATCH returns nanoseconds.
func parseModified(api *client.EntitlementAPI) (time.Time, bool) {
	if api == nil || api.Modified == nil || *api.Modified == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, *api.Modified)
	if err != nil {
		return time.Time{}, false
	}
	return t.Truncate(time.Millisecond), true
}
