// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package access_profile

import (
	"context"
	"testing"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestKeepEmptyApprovalSchemes(t *testing.T) {
	one := []approvalSchemeModel{{ApproverType: types.StringValue("MANAGER"), ApproverID: types.StringNull()}}
	config := func(s []approvalSchemeModel) *accessProfileModel {
		return &accessProfileModel{
			AccessRequestConfig: &accessRequestConfigModel{ApprovalSchemes: s},
			RevokeRequestConfig: &revokeRequestConfigModel{ApprovalSchemes: s},
		}
	}

	for name, tc := range map[string]struct {
		prior     []approvalSchemeModel
		wantEmpty bool // [] rather than null
	}{
		"empty list is kept":           {prior: []approvalSchemeModel{}, wantEmpty: true},
		"null stays null":              {prior: nil},
		"removed schemes show as null": {prior: one},
	} {
		t.Run(name, func(t *testing.T) {
			var got accessProfileModel
			diags := got.FromAPI(context.Background(), &client.AccessProfileAPI{
				AccessRequestConfig: &client.RequestabilityAPI{},
				RevokeRequestConfig: &client.RevocabilityAPI{},
			})
			if diags.HasError() {
				t.Fatal(diags)
			}
			got.keepEmptyApprovalSchemes(config(tc.prior))

			for block, schemes := range map[string][]approvalSchemeModel{
				"access": got.AccessRequestConfig.ApprovalSchemes,
				"revoke": got.RevokeRequestConfig.ApprovalSchemes,
			} {
				if len(schemes) != 0 || (schemes != nil) != tc.wantEmpty {
					t.Errorf("%s approval_schemes = %#v, want empty list: %t", block, schemes, tc.wantEmpty)
				}
			}
		})
	}

	t.Run("revoke block dropped by the API", func(t *testing.T) {
		got := &accessProfileModel{}
		got.keepEmptyApprovalSchemes(config([]approvalSchemeModel{}))
		if got.RevokeRequestConfig == nil || got.RevokeRequestConfig.ApprovalSchemes == nil {
			t.Fatalf("revoke_request_config = %#v, want approval_schemes = []", got.RevokeRequestConfig)
		}
	})

	t.Run("schemes added outside Terraform show as drift", func(t *testing.T) {
		got := config(one)
		got.keepEmptyApprovalSchemes(config([]approvalSchemeModel{}))
		if len(got.AccessRequestConfig.ApprovalSchemes) != 1 || len(got.RevokeRequestConfig.ApprovalSchemes) != 1 {
			t.Fatal("API schemes were overwritten by the empty prior value")
		}
	})
}
