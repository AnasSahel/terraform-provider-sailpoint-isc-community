# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- **`sailpoint_access_profile` no longer fails with "inconsistent result after apply" when `approval_schemes = []`.** SailPoint reads an empty approval chain back as absent; the provider now keeps your empty list, for both `access_request_config` and `revoke_request_config`. (#228)

## [3.4.0] - 2026-12-18

### Added

- **`sailpoint_managed_cluster` data source.** Looks up a managed (VA) cluster by `id` or exact `name`, so `sailpoint_source.cluster.id` no longer needs a hardcoded, tenant-specific ID. The API has no reliable name filter, so the provider lists all clusters and matches the name itself. Key material is never read into state. (#204)
- **`sailpoint_managed_client` data source.** Reads a virtual appliance (managed client) by `id`, or by exact `name` optionally narrowed with `cluster_id`, and exposes its cluster, status, version, IP and last-seen time. The client secret, alert key and VA download URL are never read into state. (#205)
- **`sailpoint_approval_config` resource.** Manages approval reminders, escalation, timeout and fallback approver for a role, access profile, entitlement or the whole tenant, on the experimental `/generic-approvals/v1/config` API. Settings you leave out keep SailPoint's value. Destroy deletes the object's own config so it inherits the tenant config again; for the tenant config, destroy only removes it from state. Import with `<scope>/<object_id>`. (#203)
- **`sailpoint_role` membership criteria gain `values`.** A criteria node takes `values`, a list of strings, instead of `string_value`, at all three levels, and the data source exposes it. The SailPoint UI saves every criteria row as `values`, so UI-built roles now import and plan clean instead of losing their values and having their membership rewritten on the next apply. Set exactly one of the two on a leaf and neither on `AND`/`OR`; plan-time validation now enforces this. Order is kept, and configurations using `string_value` are unchanged. Contributed by Aaron Glass. (#212)
- **`sailpoint_role.access_request_config` gains `dimension_schema` and `form_definition_id`.** `dimension_schema.dimension_attributes` lists the identity attributes a dynamic role's dimensions are keyed on (`name`, `display_name`, and `derived`, which defaults to `true`), and `form_definition_id` sets the form shown to the requester. Both are also exposed by the `sailpoint_role` data source. Leaving them out keeps the role's current values, so changing another access request setting no longer strips a dynamic role's dimension schema. Contributed by Aaron Glass. (#212)

### Changed

- **Changing `sailpoint_role.dimensional` now replaces the role.** The roles API does not patch `dimensional`, and the provider used to send `replace /dimensional`. (#212)
- **`sailpoint_role.access_request_config` keeps SailPoint's values for settings you leave out.** The block itself and its `comments_required`, `denial_comments_required`, `reauthorization_required` and `require_end_date` are now read back from SailPoint when left out of the configuration, instead of being removed. (#212)
- **Applies that change a `sailpoint_entitlement` can take up to about a minute longer.** ISC's GET lags 30 to 60 seconds behind a PATCH, so the provider now waits (up to 2 minutes) until GET returns the patched entitlement before saving state. (#221)

### Deprecated

- **`sailpoint_role.dimension_refs`** is deprecated as an input. SailPoint fills it from the role's dimensions, and the provider no longer sends it on create or update. Remove it from the configuration; it remains readable and will become read-only in a future major version. (#212)

### Fixed

- **Creating a `sailpoint_role` without `segments` or `access_request_config` no longer fails** with `Provider produced inconsistent result after apply` and leaves the role tainted. `segments` defaults to `[]`, and `access_request_config` is read back from SailPoint. Existing state needs no migration. (#212)
- **Creating a `sailpoint_workflow` with `enabled = true` no longer fails with `400 failed to create workflow in an enabled state`.** 3.3.0 fixed the plan, but the create call still sent `enabled: true`. The workflow is now always created disabled, then enabled in the same apply. (#175)
- **`sailpoint_launcher` no longer shows a permanent diff when `owner` is left out.** ISC stamps the owner on every write, and the provider used to plan it back to null on every run. `owner.type` and `owner.id` are now Optional+Computed, and `reference.name` keeps its value unless `reference.id` changes. Remove the `owner` block if you still have one. (#209)
- **`sailpoint_source_attribute_sync_config` adoption fixed.** Three errors are gone: a `Value Conversion Error` when `source` is unknown at plan, a `400` when an identity attribute was renamed since the sync config was saved (the current `displayName` is now sent), and `Invalid attribute name` for an entry declared `enabled = false` that ISC had dropped (it is now treated as converged). An absent entry declared `enabled = true` still errors. (#211)
- **`sailpoint_entitlement` update after import no longer fails with `inconsistent result after apply`.** The PATCH response returns `created` with more precision and another `source.name` than GET. Read-only fields (`created`, `source`, `attribute`, `value`, `source_schema_object_type`, `cloud_governed`) now keep their state value on update. (#221)
- **`sailpoint_workflow` `sp:http` steps no longer taint the workflow over auth references.** ISC mints its own `refID` on create and sometimes drops `paramID`/`refID`, also inside `sp:loop`. State now keeps the configured values, updates send the `refID` ISC holds, and create warns, naming each step, when ISC did not store a reference (set its authentication in the Workflow Builder). `ignore_json_changes` is no longer needed for `refID`. (#221)
- **`sailpoint_source_correlation_config` update after import no longer fails** with `was null, but now cty.False` on `complex`, `ignore_case`, `match_mode` or `name`. Prior values are now carried into the plan only when known, and matched by `property` + `value` instead of list position, so reordering assignments no longer swaps their flags. (#221)

## [3.3.0] - 2026-10-13

### Added

- **`sailpoint_application` resource and data source.** Manages source apps (the applications within a source shown in the request center and used for password management) on the experimental `/source-apps/v1` API. The resource creates the app, then applies `enabled`, `provision_request_enabled`, `app_center_enabled` and `owner` with a follow-up JSON Patch, since the create call does not accept them. Attributes left out of the configuration keep their server value instead of being reset. Import by ID is supported. The data source looks up an app by `id` or by exact `name`. Ported from André Faria's fork. (#194)
- **`sailpoint_source` data source lookup by `name`.** The data source accepts `name` as an alternative to `id` (exactly one must be set) and fails when zero or several sources match. This also fixes the data source failing on every read since #121. Name-based lookup was first designed by André Faria in his fork. (#195)
- **`sailpoint_entitlement` data source lookup by filters.** Besides `id`, the data source accepts any combination of `name`, `value`, `attribute` and `source_id`, and must match exactly one entitlement. This lets you adopt an entitlement ISC generates (for example for an `INTERACTIVE_PROCESS` launcher) without hardcoding a tenant-specific ID. (#180)

### Changed

- **Move to SailPoint's per-API versioned endpoints (`/<api>/v1`).** Every resource, data source and action, except entitlements, now calls the per-API versioned paths (`/sources/v1`, `/roles/v1`, `/transforms/v1`, `/workflows/v1`, …) instead of `/v2025` and `/beta`. The request and response bodies are identical, so there is nothing to change in configuration or state. `sailpoint_source_attribute_sync_config` moves from `/beta` to `/sources/v1` and now sends `X-SailPoint-Experimental: true`, which that endpoint requires.
- **Governance groups move to `/workgroups/v1`.** Fixes governance group calls on tenants where the old path no longer answers. (#182)
- **Entitlements move to `/entitlements/v1`, with privilege levels.** `sailpoint_entitlement` and its data source now call `/entitlements/v1`. That API replaces the boolean `privileged` with a privilege level (`HIGH`, `MEDIUM`, `LOW`, `NONE`), so both gain `privilege_level` (the entitlement's direct level, patchable on the resource through a privilege override), `effective_privilege_level` (read-only, includes inherited levels) and `tags` (read-only; the API does not patch tags). Existing state needs no migration.

### Deprecated

- **`sailpoint_entitlement.privileged`** is deprecated in favour of `privilege_level`. It keeps working: it reads `true` unless the level is `NONE`, and setting it writes `HIGH` (`true`) or `NONE` (`false`) only when it differs from the current value. It cannot be combined with `privilege_level`. Behaviour change: an entitlement at level `LOW` or `MEDIUM` now reads `privileged = true`. The attribute will be removed in a future major version.

### Fixed

- **Launcher `owner` no longer required, and no longer fails apply.** ISC rewrites a launcher's owner with the identity behind the calling credentials on every create and update. The provider required `owner` and kept the planned value, so an owner other than the caller produced a permanent diff and `inconsistent result after apply`. `owner` is now Optional+Computed, always read back from the API, and deprecated as an input: remove it from configuration. `sailpoint_workflow.modified_by` is server-stamped the same way and no longer pins its prior value, fixing the same error on workflow updates. (#177)
- **Workflow created with `enabled = true` no longer fails at plan.** The provider used to force the planned `enabled` to `false` on create, which Terraform and OpenTofu reject as an invalid plan ("planned value cty.False does not match config value cty.True"), blocking the whole plan. The configured value is now kept: the workflow is created (the API always creates it disabled) and then enabled in the same apply. If enabling fails, the created workflow is kept in state as tainted and the error is reported. (#175)
- **`sailpoint_source_schema` no longer needs `ignore_changes = [attributes]`.** `attributes` is now a set matched by content, so a schema whose attributes come back from ISC in another order than the config plans nothing (and no longer fails the apply with "inconsistent result"), and adding or removing one attribute is a single-element diff. When `is_multi`, `is_entitlement` or `is_group` is omitted, the value already on the schema is carried over (matched by attribute `name`) instead of being planned as `(known after apply)` on every run. The `sailpoint_source_schema` data source's `attributes` is a set too, so index it with a `for` expression rather than `[0]`. Existing state needs no migration. (#165, #167)
- **`sailpoint_identity` data source no longer fails on multi-valued attributes.** Non-string attribute values (lists, numbers, booleans, objects) are exposed as compact JSON text, usable with `jsondecode()`; string values are unchanged. (#171)
- **Identity attributes created in parallel no longer get lost.** ISC acknowledged concurrent creates but kept only one. Writes are now serialized, and each create is read back before the provider records it in state. (#179)
- **Entitlement in-place updates no longer fail on unknown computed attributes.** (#185)
- **No more spurious diffs on `sailpoint_lifecycle_state.description` and `sailpoint_form_definition.used_by`.** `description` keeps the server value when omitted; `used_by` is now read-only. (#166, #176)
- **Removing a workflow trigger no longer fails the apply** when the workflow cannot be re-enabled without it; that case is now a warning. (#178)
- **Provider no longer hangs when its access token expires** during a long run (a lock was taken twice on token refresh).

## [3.2.0] - 2026-06-24

### Added

- **Source `ignore_json_changes`** — `sailpoint_source` now supports the provider-wide `ignore_json_changes` list for paths inside `connector_attributes`, consistent with the `transform` and `workflow` resources. Entries take the form `connector_attributes.<json-path>` (e.g. `connector_attributes.domainSettings[*].password`). A declared path is fully ignored in **plan and apply**: a server-managed or masked nested field is absent from the managed `connector_attributes` (so it never produces a phantom diff) and its server value is never overwritten on apply. Drift on non-ignored sibling fields is still surfaced. (#162)
- Internal `jsonpath.RemovePaths` / `RemovePathsInJSON` and `ignorejson.Remainders` helpers underpinning the prune-on-read behaviour. (#162)

### Deprecated

- **Source `ignore_attributes_paths`** is deprecated in favour of `ignore_json_changes`. Existing configurations keep working unchanged; migrate `$.<path>` entries to `connector_attributes.<path>`. The attribute will be removed in a future major version. (#162)

### Fixed

- **`sailpoint_source` phantom diff on ignored nested secrets.** `ignore_attributes_paths` was only consulted in the apply PATCH, never in Read or `ModifyPlan`, so a nested field the API returns masked (`"********"`) produced a permanent `1 to change` that never reached `No changes`. Ignored paths are now pruned from the projected `connector_attributes` on read, so the resource converges. (#162)

## [3.1.0] - 2026-06-10

### Added

- **Source Attribute Synchronization** — new `sailpoint_source_attribute_sync_config` resource and data source, plus the `sailpoint_sync_source_attributes` provider action. (#91)
  - **`sailpoint_source_attribute_sync_config`** (resource + data source): manages which identity attributes are synced to a source's accounts (the per-attribute `enabled` flags). Adopt-only lifecycle — Create reads the existing config and applies declared `enabled` flags via PUT, Update sends a full PUT, and Delete is a no-op (the config always exists for a source). Partial management is supported: attributes you don't list keep their current server value, so a subset can be managed without disabling the rest. Importable by source ID. Backed by the Beta `/beta/sources/{id}/attribute-sync-config` API; requires `ORG_ADMIN`.
  - **`sailpoint_sync_source_attributes`** (action): triggers a one-time attribute sync for a source (`POST /v2025/sources/{id}/synchronize-attributes`, experimental). Usable standalone or as a lifecycle `action_trigger` to resync automatically after the sync config changes. Requires Terraform >= 1.14 and `ORG_ADMIN`; propagation is asynchronous.
  - First provider Action and first Beta-API resource — the provider now implements `provider.ProviderWithActions`.

## [3.0.0] - 2026-06-10

### Changed

- **BREAKING — Workflow `definition.steps` is now a typed map.** It was an opaque `jsonencode({...})` string; it is now an HCL map keyed by step name. Each step is an object: `type` (required), `action_id`, `attributes` (JSON), `next_step`, `display_name`, `version_number`, `catch` (JSON), and `config` (JSON catch-all for any other top-level step keys, e.g. `choiceList`/`defaultStep` on `type = "choice"` steps). Existing state is migrated automatically by the v0/v1 → v2 state upgraders, but **you must update your configuration** — see _Migration_. (#141)
- **BREAKING — Workflow `enabled` no longer auto-toggles, and converges.** SailPoint cannot create a workflow in the enabled state, so the provider now always creates a workflow disabled; a declared `enabled = true` is applied on the _next_ apply. The attribute stays `Optional` (default `false`) and the provider never silently flips it. (#140)
- **BREAKING — Automatic `sp:http` refID masking removed.** The built-in suppression of server-minted `param_oauth.refID` / `param_header.refID` / `param_oauth_scopes.refID` is gone, replaced by the practitioner-driven `ignore_json_changes`. If you use `sp:http` steps, declare those paths — see _Migration_. (#142)

### Added

- **Workflow `ignore_json_changes`** — a resource-level list of paths whose drift inside JSON step fields the provider should ignore, analogous to `lifecycle.ignore_changes` but reaching _inside_ a JSON string. Paths look like `definition.steps['<step>'].attributes.param_oauth.refID` (fields `attributes` / `config` / `catch`). The provider keeps your value at those paths so server-minted values never surface as drift. (#142, #147)
- Internal `jsonpath` helpers — bracket-quoted key parsing (`['key']` / `["key"]`) and `PreservePathsInJSON` — underpinning `ignore_json_changes`. (#145)

### Fixed

- **Workflow `definition.steps` round-trip** (also released as 2.4.6): every Create/Read/Update, `terraform import`, and the data source failed on any workflow with a definition in 2.4.4/2.4.5. (#139)
- **Workflow trigger changes on an enabled workflow**: ISC rejects patching an enabled workflow, so creating/updating/deleting a `sailpoint_workflow_trigger` against an enabled workflow failed. The provider now wraps trigger mutations in a disable → patch → re-enable cycle, restoring the enabled state even if the patch errors. (#135)

### Migration

**1. `definition.steps` — convert `jsonencode` to an HCL map**

Before (≤ 2.4.x):

```hcl
definition {
  start = "Send Email"
  steps = jsonencode({
    "Send Email" = { actionId = "sp:send-email", attributes = { ... }, nextStep = "End", type = "action" }
    "End"        = { type = "success" }
  })
}
```

After (3.0.0):

```hcl
definition {
  start = "Send Email"
  steps = {
    "Send Email" = {
      type       = "action"
      action_id  = "sp:send-email"
      attributes = jsonencode({ ... })
      next_step  = "End"
    }
    "End" = { type = "success" }
  }
}
```

Promoted keys: `type`, `action_id`, `attributes`, `next_step`, `display_name`, `version_number`, `catch`. Any other top-level step key (e.g. `choiceList` / `defaultStep` on a `type = "choice"` step) goes into `config = jsonencode({ ... })`.

**2. `sp:http` steps — re-declare ignored refIDs**

The automatic refID masking is gone. Add the minted paths to `ignore_json_changes`:

```hcl
ignore_json_changes = [
  "definition.steps['<step>'].attributes.param_oauth.refID",
  "definition.steps['<step>'].attributes.param_header.refID",
  "definition.steps['<step>'].attributes.param_oauth_scopes.refID",
]
```

**3. `enabled`** — no config change required. Creating a _new_ workflow with `enabled = true` now takes two applies (created disabled, enabled on the next apply). Existing enabled workflows are unaffected.

**4. State** — migrates automatically on the first plan/apply with 3.0.0 (v1 → v2 upgrader). Run `terraform plan` after upgrading and confirm it reports **no changes** beyond your intended config edits.

## [2.4.6] - 2026-06-09

### Fixed

- **Workflow**: `definition.steps` round-trip was broken in 2.4.4 and 2.4.5 — every Create, Read, Update, `terraform import`, and the `sailpoint_workflow` data source failed on any workflow that has a `definition`. `ToAPI` silently dropped the steps, and `FromAPI` raised _"Invalid Object Attribute Type"_. Both directions now use the `workflowStepsValue` custom value type, with a `ToAPI` → `FromAPI` round-trip regression test. (#139)

## [2.4.5] - 2026-06-08

### Fixed

- **Source**: `connector_attributes` now correctly honours its documented partial-management contract on every refresh and after `terraform import`. Previously the Read path copied prior state verbatim, which (a) hid real drift when the server changed the value of a declared key, and (b) left the full API response — including server-managed keys such as `status`, `healthy`, `since`, and credential blobs — in state after an import, causing the next plan to show a spurious diff removing every undeclared key.

  The fix has two parts:

  1. **Read projection** (`projectConnectorAttributes`): on each refresh, the provider re-reads the current server value for every key the user declared in config, and writes only those keys to `connector_attributes`. Server-injected keys are suppressed. Real drift on declared keys (e.g., a server-side normalisation of `cloudDisplayName`) is now correctly surfaced in the plan.

  2. **ModifyPlan projection**: on `terraform import` there is no prior state to project against, so the Read fallback sets `connector_attributes` to the full API response. `ModifyPlan` then projects it down to the config's declared key set before the diff is computed, so the plan reaches zero changes without requiring an intermediate apply.

  `connector_attributes_all` (computed, full set) is unaffected by both changes.

### Added

- **Testing**: `terraform-plugin-testing` added as a test dependency; first acceptance tests for `sailpoint_source` (`TestAccSource_connectorAttributesPartialManagement`, `TestAccSource_importZeroDiff`) covering create → refresh zero-diff → update declared key → import zero-diff.

## [2.4.4] - 2026-04-27

### Fixed

- **Workflow**: creating a `sailpoint_workflow` whose `definition.steps` contains an `sp:http` step with Storage Parameter auth (`param_oauth`, `param_header`, `param_oauth_scopes`) no longer fails the first apply with "inconsistent result after apply". SailPoint mints a fresh `refID` for each Storage Parameter reference at workflow POST time regardless of what the client sends; the provider now considers those `refID` paths semantically equal across plan and state via a custom JSON type (`workflowStepsType`). A `TF_LOG=debug` line is emitted whenever a divergence is masked, so users can audit what the provider is hiding. Closes #90.

### Added

- **Internal**: `workflowStepsType`, a custom string type extending `jsontypes.NormalizedType` with a `SemanticEquals` implementation that ignores server-minted JSON paths grouped by step `actionId`. New minted fields can be added to `ignoredFieldsByActionID` as they are discovered upstream.

## [2.4.3] - 2026-04-27

### Fixed

- **Lifecycle State**: `access_profile_ids = []` no longer fails the first apply with "inconsistent result after apply". The SailPoint API normalizes an empty list to `null` in its response; the provider now re-projects that to an empty list and adds a `[]` schema default so writing `[]`, omitting the attribute, and reading back from the API are all equivalent. Closes #107.
- **Launcher**: `owner.type = "IDENTITY"` is now normalized to `"USER"` at plan time. The SailPoint Launchers API silently rewrites `IDENTITY` to `USER` server-side; the previous behavior left the plan with `"IDENTITY"` and triggered "inconsistent result after apply" when the API echoed back `"USER"`. The launcher is the only resource with this server-side normalization — `sailpoint_workflow` accepts `IDENTITY` unchanged. Closes #106.
- **Source**: `owner.name` and `cluster.name` are now re-resolved by the API when the user changes `owner.id` or `cluster.id`. The previous `UseStateForUnknown` plan modifier pinned the stale prior name into the plan and the framework rejected the apply with "inconsistent result after apply"; a new conditional plan modifier preserves the no-op-plan behavior while letting the API resolve fresh names when the underlying id changes. Closes #101.

### Added

- **Internal**: `internal/common/planmodifiers` package with two reusable plan modifiers (`NormalizeString` for server-side enum normalization, `UseStateForUnknownUnlessSiblingChanges` for server-resolved attributes derived from a sibling). Used by the fixes above; available for future resources.

## [2.4.2] - 2026-04-26

### Fixed

- **Error handling**: 4xx responses from SailPoint no longer surface as the opaque `resty: content decoder not found` error. The SailPoint edge (Cloudflare) returns a non-standard `Content-Encoding: UTF-8` header on some 4xx responses — Resty v3 only knows `gzip`/`deflate` by default and bailed before the JSON body could be read, masking the real API error message. The provider now registers a no-op decompresser for `UTF-8` so the response body flows through to the per-resource error formatters. Affects every resource that hits a 4xx with this header (transform create, identity profile update, etc.). Closes #81.

## [2.4.1] - 2026-04-13

### Fixed

- **Workflow**: `execution_count` and `failure_count` no longer cause "Provider produced inconsistent result after apply" errors when updating a workflow that has been executed at least once. These fields are server-side live metrics — SailPoint resets them to 0 on every PUT — so the `UseStateForUnknown` plan modifier was removed and the values are now refreshed unconditionally on every Read.

## [2.4.0] - 2026-04-12

### Added

- **Access Profile**: New `sailpoint_access_profile` resource and data source
  - Core IAM building block bundling entitlements from a single source
  - Nested `access_request_config` with approval schemes and max permitted access duration
  - Nested `revoke_request_config` with approval schemes
  - 3-level `provisioning_criteria` tree
  - `additional_owners` (IDENTITY or GOVERNANCE_GROUP)
  - `entitlements` and `segments` sets
  - JSON Patch update strategy with coupled source + entitlements changes
- **Role**: New `sailpoint_role` resource and data source
  - Top of the access hierarchy: bundles access profiles and entitlements
  - Union-typed `membership`: `STANDARD` criteria tree or `IDENTITY_LIST`
  - 3-level criteria tree with typed `key` (IDENTITY, ACCOUNT, ENTITLEMENT)
  - Role-specific `revoke_request_config` with comment-required fields
  - `dimensional` flag + `dimension_refs` for dimensional roles
- **Entitlement**: New `sailpoint_entitlement` resource and data source (adopt-only lifecycle)
  - Adopts existing entitlements by ID (no create/delete via API — aggregation-managed)
  - Patchable metadata: `name`, `description`, `requestable`, `privileged`, `owner`, `segments`
  - Delete is a no-op with warning diagnostic (entitlement persists in ISC)
- **Segment**: New `sailpoint_segment` resource and data source
  - Controls visibility of access items by identity criteria
  - `visibility_criteria` expression tree (root `EQUALS` or `AND` branch with `EQUALS` children)
  - Active/inactive toggle

### Fixed

- **Client**: Surface real API errors instead of `resty: content decoder not found` — force `Accept-Encoding: identity` so responses aren't compressed with a codec Resty v3 can't decompress

## [2.3.4] - 2026-04-12

### Fixed

- **Identity Profile**: Fix import failure caused by `authoritative_source` not accepting null during `ImportState` — changed field to pointer type to match the `owner` pattern

## [2.3.3] - 2026-04-12

### Fixed

- **Form Definition**: Normalize empty strings from API to null for `default_value_label` and `element` fields in `form_conditions` effect config, preventing "inconsistent result after apply" errors
- **Form Definition**: Send empty arrays instead of null in PATCH operations for `form_input`, `form_conditions`, and `used_by` list fields, preventing 400 errors when removing these attributes
- **Workflow**: Preserve trigger configuration during PUT updates — previously, updating any workflow field would reset the trigger to an empty object

### Changed

- Bump `github.com/hashicorp/terraform-plugin-framework` from 1.16.1 to 1.19.0
- Bump `github.com/hashicorp/copywrite` from 0.24.1 to 0.25.2
- Bump GitHub Actions: `actions/setup-go` v6.3.0, `crazy-max/ghaction-import-gpg` v7.0.0, `goreleaser/goreleaser-action` v7.0.0, `hashicorp/setup-terraform` v4.0.0
- Update copyright headers from HashiCorp to IBM Corp. via copywrite 0.25.2

## [2.3.2] - 2026-03-17

### Fixed

- **Form Definition**: Fix "inconsistent result after apply" error caused by `omitempty` dropping empty `validations` arrays and `key` strings during JSON round-trip of `form_elements`
- **Form Definition**: Add missing `Config` field to `FormElementValidation` to preserve validation config objects (e.g., `MIN_LENGTH` with min value)

## [2.3.1] - 2026-03-15

### Fixed

- **Source**: Change `features` from List to Set to prevent spurious plan diffs caused by API returning features in different order

## [2.1.1] - 2026-02-13

### Fixed

- Resolve phantom plan drift in identity profile resource — computed attributes no longer show `(known after apply)` on every plan
- Add `UseStateForUnknown()` plan modifiers to computed attributes in `launcher`, `lifecycle_state`, and `source_schema` resources

### Added

- Example usage and import script for `sailpoint_identity_profile` resource documentation

### Changed

- Bump `github.com/stretchr/testify` from 1.10.0 to 1.11.1
- Bump `github.com/hashicorp/terraform-plugin-framework` from 1.16.0 to 1.16.1
- Bump `github.com/hashicorp/terraform-plugin-log` from 0.9.0 to 0.10.0
- Bump `github.com/hashicorp/terraform-plugin-docs` from 0.23.0 to 0.24.0
- Bump `github.com/hashicorp/copywrite` from 0.22.0 to 0.24.1
- Bump GitHub Actions: `actions/checkout` v6.0.2, `actions/setup-go` v6.2.0, `golangci/golangci-lint-action` v9.2.0, `dessant/lock-threads` v6.0.0

## [2.1.0] - 2026-02-10

### Added

- **Source Provisioning Policy**: New `sailpoint_source_provisioning_policy` resource and data source
  - Full CRUD support for provisioning policies that define fields and transforms for source operations (CREATE, UPDATE, DELETE, ENABLE, DISABLE, etc.)
  - REST client methods for Get, Create, Update (PUT), and Delete operations
  - Resource supports `source_id` and `usage_type` as compound identifier with `RequiresReplace` semantics
  - Import support using `source_id/usage_type` format (e.g., `2c91808a.../CREATE`)
  - Fields support nested `transform` and `attributes` as JSON objects via `jsontypes.Normalized`
  - Data source for reading existing provisioning policies by source and usage type
  - Comprehensive examples showing policies with transforms, attributes, and minimal configurations
  - Full documentation with example usage and import instructions

### Changed

- API coverage increased from 9/83 to 10/83 endpoints (12.0%)
- README updated with new resource in the Resources & Data Sources table

## [2.0.0] - 2026-02-07

### BREAKING CHANGES

- Complete provider restructure from monolithic layout (`internal/provider/{models,schemas,resources,datasources}/`) to service-based architecture (`internal/services/<resource>/`)
- Client package moved from `internal/provider/client/` to `internal/client/`
- Removed `sailpoint_access_profile` resource and data source
- Removed `sailpoint_entitlement` data source
- Removed legacy schema builder pattern in favor of inline schemas

### Added

- **Identity Profile**: New `sailpoint_identity_profile` resource and data source for managing identity profiles and attribute mappings
- Common helpers package at `internal/common/`
- Scenario-based example files for all resources (e.g., `basic.tf`, `access_request.tf`, `conditional_form.tf`)

### Changed

- All resources reorganized into `internal/services/<resource>/` packages where model, data source, and resource live together
- Workflow steps documentation updated with vault reference guidance for secrets (`$.secrets.<uid>`)
- All examples updated from single `resource.tf`/`data-source.tf` files to clearer scenario-based files
- Documentation and README updated with current API coverage (8/83 endpoints)

### Removed

- `sailpoint_access_profile` resource, data source, and all related code (schemas, models, examples, docs)
- `sailpoint_entitlement` data source and all related code (schemas, models, examples, docs)
- Legacy schema builder interfaces and pattern (`internal/provider/schemas/`)
- Legacy model package (`internal/provider/models/`)
- Old-style example files replaced by scenario-based examples

## [1.0.2] - 2025-01-19

### Fixed

- **Identity Attribute**: Fixed "Provider produced inconsistent result after apply" error for `properties` field in sources
  - Applied `jsontypes.Normalized` to the `properties` field for semantic JSON comparison
  - Prevents state drift when API normalizes JSON casing (e.g., `ruleType: "identityAttribute"` → `"IdentityAttribute"`)

## [0.7.2] - 2025-11-26

### Fixed

- **Form Definition**: Fixed "Provider produced inconsistent result after apply" error for `validations` field in form elements
  - Preserve null vs empty array distinction for optional `validations` field
  - When `validations` is not specified in Terraform config, it remains null even if API returns empty array
  - When `validations` is explicitly set to `[]`, it's properly maintained as empty array
  - Added plan preservation logic to maintain user intent for optional fields

### Changed

- **Form Definition**: Refactored form_elements from JSON string to structured nested objects
  - `form_elements` is now a list of typed objects with `id`, `element_type`, `key`, `config`, and `validations` fields
  - Improved type safety and validation for form element configurations
  - Better schema documentation and Terraform plan output
- **Form Conditions**: Cleaned up unnecessary empty slice initializations in conversion logic

## [0.6.1] - 2025-01-18

### Fixed

- **Form Definition**: Fixed "Provider produced inconsistent result" error for `used_by` field
  - Preserve null vs empty list distinction when API returns empty/null values
  - Remove Computed flag from `used_by` to fix "unknown value" errors
  - Align with FormInput and FormConditions patterns for consistent behavior

### Changed

- **All Resources**: Applied jsontypes.Normalized to all JSON string fields for consistent JSON key ordering
  - Transform: `attributes` field now uses jsontypes.Normalized
  - Form Definition: `form_elements` field now uses jsontypes.Normalized
  - Workflow: `definition.steps` and `trigger.attributes` fields now use jsontypes.Normalized
  - Prevents state drift from JSON key reordering by the API

## [0.5.1] - 2025-01-15

### Removed

- **Examples Cleanup**: Removed examples for resources that are not yet implemented
  - Removed managed-cluster examples (resource and data source)
  - Removed lifecycle-state examples (resource and data sources)
  - Removed identity-attribute examples (resource and data sources)
  - Total: 30 files removed, 5,235 lines deleted

### Changed

- **Documentation**: Updated `examples/README.md` to reflect only currently implemented resources
  - Transform (resource and data source)
  - Form Definition (resource and data source)
  - Workflow (resource and data source)

This release ensures all documentation and examples match the actual provider capabilities, improving clarity for users.

## [0.5.0] - 2025-01-15

### Added

- **Workflow Resource** (`sailpoint_workflow`): Complete CRUD implementation for managing SailPoint Workflows
  - Full workflow lifecycle management (create, read, update, delete)
  - Structured object fields for better usability:
    - `owner`: Object with type, id, and name fields
    - `trigger`: Object with type, display_name, and attributes
    - `definition`: Object with start step and steps configuration
  - Automatic workflow disabling before deletion (API requirement)
  - Support for all trigger types (EVENT, SCHEDULED, REQUEST_RESPONSE)
  - Import support for existing workflows
  - Comprehensive error handling with resource context

- **Workflow Data Source** (`sailpoint_workflow`): Read existing workflows by ID
  - Retrieve complete workflow configuration
  - Access all workflow properties including computed fields

- **Documentation**:
  - Comprehensive workflow examples:
    - Email notification workflow with event trigger
    - Approval workflow with conditional logic
    - Scheduled workflow with cron trigger
  - Data source examples with workflow cloning pattern
  - Complete API documentation for workflow resource and data source

- **Client Types**:
  - `WorkflowDefinition`: Structured type for workflow logic
  - `WorkflowTrigger`: Enhanced trigger type with displayName support
  - Improved type safety across workflow operations

### Changed

- **CLAUDE.md**: Updated Git workflow to require explicit user validation before merging to main
- **Project Structure**: Added workflow-specific models and schemas
  - `workflow_definition.go`: Definition model with start and steps
  - `workflow_trigger.go`: Trigger model with type, displayName, and attributes
  - Enhanced workflow schema with nested object attributes

### Removed

- Cleaned up obsolete files from `_ignore/` directory

## [0.3.0] - 2025-01-05

### Added

- **Transform Resource** (`sailpoint_transform`): Complete CRUD implementation for managing SailPoint Transforms
  - Support for all 31 transform types (upper, lower, concatenation, conditional, dateFormat, etc.)
  - Immutable `name` and `type` fields with `RequiresReplace` plan modifier
  - Flexible JSON-based `attributes` configuration
  - Import support for existing transforms
  - Comprehensive error handling with operation context

- **Transform Data Source** (`sailpoint_transform`): Read existing transforms by ID
  - Retrieve transform configuration details
  - Access computed fields (id, internal status)

- **Documentation**:
  - Comprehensive README with installation, usage, and troubleshooting guides
  - Quick Start Guide (`examples/QUICKSTART.md`) with step-by-step deployment instructions
  - 15+ detailed Transform resource examples covering basic to complex use cases
  - Transform data source examples with practical patterns
  - Provider configuration examples (environment variables, tfvars, inline)
  - Complete API documentation for all resources and data sources

- **Development Workflow**:
  - Git workflow documentation (`.claude/workflow.md`)
  - Feature branch workflow with conventional commits
  - CLAUDE.md with development guidelines and architecture overview

### Changed

- **Project Structure**: Refactored provider into modular architecture
  - Separated resources into `internal/provider/resources/`
  - Separated data sources into `internal/provider/datasources/`
  - Separated schemas into `internal/provider/schemas/`
  - Separated models into `internal/provider/models/`
  - Consistent naming convention: `*_resource.go` and `*_data_source.go`

- **Client Package**: Improved organization
  - Extracted error handling to `errors.go` with `ErrorContext` pattern
  - Created `patch.go` for JSON Patch operations
  - Created `types.go` for shared type definitions
  - Enhanced error messages with operation and resource context

- **Schema Organization**:
  - Renamed `common.go` files to descriptive names (`interfaces.go`)
  - Implemented SchemaBuilder pattern for reusable schemas
  - Separate schema definitions for resources and data sources

### Removed

- **Source Resource and Data Source**: Removed incomplete Source implementation
  - Removed `internal/provider/resources/source_resource.go`
  - Removed `internal/provider/datasources/source_data_source.go`
  - Removed `internal/provider/models/source.go`
  - Removed `internal/provider/schemas/source_schemas.go`
  - Removed `internal/provider/client/sources.go`

- **Utils Package**: Removed over-engineered single-function package
  - Inlined `ConfigureClient` logic into resource/datasource Configure methods
  - Follows standard Terraform provider patterns

### Fixed

- Consistent error handling across all API operations
- Proper handling of null vs unknown values in model conversions
- Type safety improvements in model-to-API conversions

## [0.2.2] - Previous Release

### Added
- Identity Attribute resource and data sources
- Lifecycle State management with account actions support
- Comprehensive examples for identity attributes and lifecycle states

### Fixed
- Improved error messages for missing configuration attributes

## [0.2.1] - Previous Release

### Changed
- Enhanced form definition models
- Improved API client functionality

## [0.2.0] - Previous Release

### Added
- Form Definition data source and resource implementations
- Enhanced source model with additional attributes
- ObjectRef model for nested attribute handling

### Changed
- Refactored SailPoint SDK structure
- Updated source schemas with computed attributes

## [0.1.0] - Initial Release

### Added
- Initial provider implementation
- Basic client authentication
- SailPoint API integration foundation

---

## Upgrade Guide

### Upgrading to v0.3.0 from v0.2.x

**Breaking Changes:**
- The Source resource (`sailpoint_source`) has been removed. If you were using this resource, you'll need to remove it from your configuration before upgrading.
- Provider structure has been reorganized, but this should not affect end users.

**New Features:**
- Transform resource is now available for managing SailPoint Transforms.

**Migration Steps:**

1. **If using Source resource**, remove it from your Terraform state:
   ```bash
   terraform state rm sailpoint_source.<resource_name>
   ```

2. **Update provider version** in your configuration:
   ```hcl
   terraform {
     required_providers {
       sailpoint = {
         source  = "AnasSahel/sailpoint-isc-community"
         version = "~> 0.3.0"
       }
     }
   }
   ```

3. **Run init and plan**:
   ```bash
   terraform init -upgrade
   terraform plan
   ```

4. **Start using Transform resources**:
   ```hcl
   resource "sailpoint_transform" "example" {
     name = "My Transform"
     type = "upper"

     attributes = jsonencode({
       input = {
         type = "accountAttribute"
         attributes = {
           attributeName = "email"
           sourceName    = "Active Directory"
         }
       }
     })
   }
   ```

### Upgrading to v2.0.0 from v1.x

**Breaking Changes:**
- The `sailpoint_access_profile` resource and data source have been removed. If you were using these, you must remove them from your state before upgrading.
- The `sailpoint_entitlement` data source has been removed. If you were using it, you must remove it from your state before upgrading.

**No HCL Changes Required for Remaining Resources:**
- The HCL configuration syntax for `sailpoint_transform`, `sailpoint_form_definition`, and `sailpoint_workflow` remains unchanged. Existing configurations will continue to work as-is.

**New Features:**
- `sailpoint_identity_profile` resource and data source are now available for managing identity profiles.

**Migration Steps:**

1. **If using Access Profile or Entitlement resources**, remove them from your Terraform state:
   ```bash
   terraform state rm sailpoint_access_profile.<resource_name>
   terraform state rm data.sailpoint_access_profile.<data_source_name>
   terraform state rm data.sailpoint_entitlement.<data_source_name>
   ```

2. **Remove** any `sailpoint_access_profile` or `sailpoint_entitlement` blocks from your `.tf` files.

3. **Update provider version** in your configuration:
   ```hcl
   terraform {
     required_providers {
       sailpoint = {
         source  = "AnasSahel/sailpoint-isc-community"
         version = "~> 2.0.0"
       }
     }
   }
   ```

4. **Run init and plan**:
   ```bash
   terraform init -upgrade
   terraform plan
   ```

---

[3.4.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v3.3.0...v3.4.0
[3.3.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v3.2.0...v3.3.0
[3.2.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v3.1.0...v3.2.0
[3.1.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v3.0.0...v3.1.0
[2.3.3]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v2.3.2...v2.3.3
[2.3.2]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v2.3.1...v2.3.2
[2.3.1]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v2.1.1...v2.3.1
[2.1.1]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v2.1.0...v2.1.1
[2.1.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v2.0.0...v2.1.0
[2.0.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v1.1.0...v2.0.0
[1.0.2]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v1.0.1...v1.0.2
[0.7.2]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.6.1...v0.7.2
[0.6.1]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.5.1...v0.6.1
[0.5.1]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.3.0...v0.5.0
[0.3.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.2.2...v0.3.0
[0.2.2]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/AnasSahel/terraform-provider-sailpoint-isc-community/releases/tag/v0.1.0