// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package entitlement

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
)

const (
	createdGET   = "2026-01-01T00:00:00.505Z"
	createdPATCH = "2026-01-01T00:00:00.50507Z"
)

func TestKeepPriorString(t *testing.T) {
	cases := []struct {
		name         string
		prior, fresh types.String
		want         types.String
	}{
		{"keeps prior over a more precise fresh value", types.StringValue(createdGET), types.StringValue(createdPATCH), types.StringValue(createdGET)},
		{"null prior takes fresh", types.StringNull(), types.StringValue(createdPATCH), types.StringValue(createdPATCH)},
		{"unknown prior takes fresh", types.StringUnknown(), types.StringValue(createdPATCH), types.StringValue(createdPATCH)},
		{"empty prior takes fresh", types.StringValue(""), types.StringValue(createdPATCH), types.StringValue(createdPATCH)},
		{"null fresh keeps prior", types.StringValue(createdGET), types.StringNull(), types.StringValue(createdGET)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := keepPriorString(tc.prior, tc.fresh); !got.Equal(tc.want) {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func mustObjectType(t *testing.T, typ tftypes.Type) tftypes.Object {
	t.Helper()
	obj, ok := typ.(tftypes.Object)
	if !ok {
		t.Fatalf("type %s is not an object", typ)
	}
	return obj
}

func sourceValue(t *testing.T, objType tftypes.Object, name string) tftypes.Value {
	t.Helper()
	sourceType := mustObjectType(t, objType.AttributeTypes["source"])
	return tftypes.NewValue(sourceType, map[string]tftypes.Value{
		"type": tftypes.NewValue(tftypes.String, "SOURCE"),
		"id":   tftypes.NewValue(tftypes.String, "src-1"),
		"name": tftypes.NewValue(tftypes.String, name),
	})
}

func ownerValue(t *testing.T, objType tftypes.Object, id string) tftypes.Value {
	t.Helper()
	ownerType := mustObjectType(t, objType.AttributeTypes["owner"])
	return tftypes.NewValue(ownerType, map[string]tftypes.Value{
		"type": tftypes.NewValue(tftypes.String, "IDENTITY"),
		"id":   tftypes.NewValue(tftypes.String, id),
		"name": tftypes.NewValue(tftypes.String, nil),
	})
}

// Reproduces issue #221 (bug 2): an owner update whose PATCH response formats
// `created` with more digits, and returns another source name, than the GET
// that filled the state.
func TestUpdate_KeepsReadOnlyFieldsFromState(t *testing.T) {
	sch, objType := mustResourceSchema(t)
	for name := range mustObjectType(t, objType.AttributeTypes["owner"]).AttributeTypes {
		if name != "type" && name != "id" && name != "name" {
			t.Fatalf("unexpected owner attribute %q; update ownerValue", name)
		}
	}

	var patched bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth/token" {
			_, _ = w.Write([]byte(`{"access_token":"test","expires_in":3600,"token_type":"bearer"}`))
			return
		}
		_, _ = io.ReadAll(r.Body)
		if r.Method == http.MethodPatch {
			patched = true
		}
		_, _ = w.Write([]byte(`{"id":"ent-1","name":"ent","attribute":"groups","value":"g",` +
			`"sourceSchemaObjectType":"group","cloudGoverned":false,` +
			`"source":{"type":"SOURCE","id":"src-1","name":"Source name from PATCH"},"owner":{"type":"IDENTITY","id":"new-owner","name":"New Owner"},` +
			`"created":"` + createdPATCH + `","modified":"2026-12-18T00:00:00.123456Z"}`))
	}))
	t.Cleanup(srv.Close)
	c, err := client.NewClient(srv.URL, "id", "secret")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	r := &entitlementResource{client: c}

	base := map[string]tftypes.Value{
		"id":      tftypes.NewValue(tftypes.String, "ent-1"),
		"created": tftypes.NewValue(tftypes.String, createdGET),
		"source":  sourceValue(t, objType, "Source name from GET"),
	}
	stateVals := map[string]tftypes.Value{"owner": ownerValue(t, objType, "old-owner")}
	planVals := map[string]tftypes.Value{"owner": ownerValue(t, objType, "new-owner")}
	for k, v := range base {
		stateVals[k] = v
		planVals[k] = v
	}

	resp := resource.UpdateResponse{State: tfsdk.State{Schema: sch, Raw: tftypes.NewValue(objType, nil)}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: sch, Raw: objectValue(objType, planVals, tftypes.UnknownValue)},
		State: tfsdk.State{Schema: sch, Raw: objectValue(objType, stateVals, nil)},
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Update diagnostics: %v", resp.Diagnostics)
	}
	if !patched {
		t.Fatal("expected a PATCH call")
	}

	var created types.String
	resp.Diagnostics.Append(resp.State.GetAttribute(context.Background(), path.Root("created"), &created)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read created: %v", resp.Diagnostics)
	}
	if created.ValueString() != createdGET {
		t.Errorf("created = %q, want the planned %q", created.ValueString(), createdGET)
	}
	var sourceName types.String
	resp.Diagnostics.Append(resp.State.GetAttribute(context.Background(), path.Root("source").AtName("name"), &sourceName)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("read source.name: %v", resp.Diagnostics)
	}
	if sourceName.ValueString() != "Source name from GET" {
		t.Errorf("source.name = %q, want the planned %q", sourceName.ValueString(), "Source name from GET")
	}
	var ownerName types.String
	resp.Diagnostics.Append(resp.State.GetAttribute(context.Background(), path.Root("owner").AtName("name"), &ownerName)...)
	if ownerName.ValueString() != "New Owner" {
		t.Errorf("owner.name = %q, want the PATCH value %q", ownerName.ValueString(), "New Owner")
	}
}

func fastReadAfterWrite(t *testing.T, timeout time.Duration) {
	t.Helper()
	oldTimeout, oldInterval, oldMax := readAfterWriteTimeout, readAfterWriteInterval, readAfterWriteMaxDelay
	readAfterWriteTimeout, readAfterWriteInterval, readAfterWriteMaxDelay = timeout, time.Millisecond, 2*time.Millisecond
	t.Cleanup(func() {
		readAfterWriteTimeout, readAfterWriteInterval, readAfterWriteMaxDelay = oldTimeout, oldInterval, oldMax
	})
}

func entitlementJSON(modified, owner string) string {
	ownerJSON := ""
	if owner != "" {
		ownerJSON = `"owner":{"type":"IDENTITY","id":"` + owner + `","name":"Owner"},`
	}
	return `{"id":"ent-1","name":"ent","attribute":"groups","value":"g","sourceSchemaObjectType":"group",` +
		`"cloudGoverned":false,"source":{"type":"SOURCE","id":"src-1","name":"Source name from GET"},` +
		ownerJSON + `"created":"` + createdGET + `","modified":"` + modified + `"}`
}

// runOwnerUpdate runs Update from "no owner" to owner "new-owner" against a fake
// tenant whose GET stays stale for staleReads calls after the PATCH.
func runOwnerUpdate(t *testing.T, staleReads int) (resource.UpdateResponse, int) {
	t.Helper()
	sch, objType := mustResourceSchema(t)
	const (
		before  = "2026-12-18T09:51:28.836Z"
		patched = "2026-12-18T09:54:48.897123105Z"
		after   = "2026-12-18T09:54:48.897Z"
	)
	var mu sync.Mutex
	gets := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/oauth/token" {
			_, _ = w.Write([]byte(`{"access_token":"test","expires_in":3600,"token_type":"bearer"}`))
			return
		}
		_, _ = io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPatch:
			_, _ = w.Write([]byte(entitlementJSON(patched, "new-owner")))
		case http.MethodGet:
			gets++
			if gets <= staleReads {
				_, _ = w.Write([]byte(entitlementJSON(before, "")))
				return
			}
			_, _ = w.Write([]byte(entitlementJSON(after, "new-owner")))
		}
	}))
	t.Cleanup(srv.Close)
	c, err := client.NewClient(srv.URL, "id", "secret")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	r := &entitlementResource{client: c}

	common := map[string]tftypes.Value{
		"id":                        tftypes.NewValue(tftypes.String, "ent-1"),
		"created":                   tftypes.NewValue(tftypes.String, createdGET),
		"source":                    sourceValue(t, objType, "Source name from GET"),
		"attribute":                 tftypes.NewValue(tftypes.String, "groups"),
		"value":                     tftypes.NewValue(tftypes.String, "g"),
		"source_schema_object_type": tftypes.NewValue(tftypes.String, "group"),
		"cloud_governed":            tftypes.NewValue(tftypes.Bool, false),
	}
	stateVals := map[string]tftypes.Value{"modified": tftypes.NewValue(tftypes.String, before)}
	planVals := map[string]tftypes.Value{"owner": ownerValue(t, objType, "new-owner")}
	for k, v := range common {
		stateVals[k] = v
		planVals[k] = v
	}

	resp := resource.UpdateResponse{State: tfsdk.State{Schema: sch, Raw: tftypes.NewValue(objType, nil)}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: sch, Raw: objectValue(objType, planVals, tftypes.UnknownValue)},
		State: tfsdk.State{Schema: sch, Raw: objectValue(objType, stateVals, nil)},
	}, &resp)
	mu.Lock()
	defer mu.Unlock()
	return resp, gets
}

func mustStateString(t *testing.T, resp resource.UpdateResponse, p path.Path) string {
	t.Helper()
	var v types.String
	if d := resp.State.GetAttribute(context.Background(), p, &v); d.HasError() {
		t.Fatalf("read %s: %v", p, d)
	}
	return v.ValueString()
}

// Second smoke-test finding on #221: right after the PATCH, GET still returned
// the entitlement without the new owner, so the next plan wanted to set it again.
// Update must wait for GET to catch up and store what GET returns.
func TestUpdate_WaitsForStaleRead(t *testing.T) {
	fastReadAfterWrite(t, 5*time.Second)
	resp, gets := runOwnerUpdate(t, 2)
	if resp.Diagnostics.ErrorsCount() > 0 || resp.Diagnostics.WarningsCount() > 0 {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gets != 3 {
		t.Errorf("GET calls = %d, want 3 (2 stale + 1 caught up)", gets)
	}
	if got := mustStateString(t, resp, path.Root("owner").AtName("id")); got != "new-owner" {
		t.Errorf("owner.id = %q, want new-owner", got)
	}
	// State holds GET's format, so the next refresh sees no change.
	if got := mustStateString(t, resp, path.Root("modified")); got != "2026-12-18T09:54:48.897Z" {
		t.Errorf("modified = %q, want GET's value", got)
	}
}

func TestUpdate_StaleReadTimeoutWarns(t *testing.T) {
	fastReadAfterWrite(t, 20*time.Millisecond)
	resp, gets := runOwnerUpdate(t, 1000)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if resp.Diagnostics.WarningsCount() != 1 {
		t.Errorf("warnings = %d, want 1: %v", resp.Diagnostics.WarningsCount(), resp.Diagnostics)
	}
	if gets < 2 {
		t.Errorf("GET calls = %d, want at least 2", gets)
	}
	// Falls back to the PATCH response, so the apply itself stays consistent.
	if got := mustStateString(t, resp, path.Root("owner").AtName("id")); got != "new-owner" {
		t.Errorf("owner.id = %q, want new-owner", got)
	}
	if got := mustStateString(t, resp, path.Root("created")); got != createdGET {
		t.Errorf("created = %q, want %q", got, createdGET)
	}
}

func TestParseModified(t *testing.T) {
	ptr := func(s string) *string { return &s }
	patch, ok1 := parseModified(&client.EntitlementAPI{Modified: ptr("2026-12-18T09:54:48.897123105Z")})
	get, ok2 := parseModified(&client.EntitlementAPI{Modified: ptr("2026-12-18T09:54:48.897Z")})
	if !ok1 || !ok2 || !patch.Equal(get) {
		t.Errorf("PATCH and GET timestamps of the same version should match at ms precision: %v vs %v", patch, get)
	}
	if _, ok := parseModified(&client.EntitlementAPI{}); ok {
		t.Error("missing modified should not parse")
	}
	if _, ok := parseModified(&client.EntitlementAPI{Modified: ptr("not a time")}); ok {
		t.Error("bad modified should not parse")
	}
}
