// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package form_definition

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/client"
	"github.com/AnasSahel/terraform-provider-sailpoint-isc-community/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const testButtons = `[{"id":"form-btn-submit","config":{"alignment":"right","label":"Send","type":"submit"}}]`

func TestFormButtonsToAPI(t *testing.T) {
	cases := map[string]struct {
		value jsontypes.Normalized
		want  string // expected formButtons in the request body, "" when the key is absent
	}{
		"set":     {jsontypes.NewNormalizedValue(testButtons), `"formButtons":[{"config":{"alignment":"right","label":"Send","type":"submit"},"id":"form-btn-submit"}]`},
		"empty":   {jsontypes.NewNormalizedValue("[]"), `"formButtons":[]`},
		"null":    {jsontypes.NewNormalizedNull(), ""},
		"unknown": {jsontypes.NewNormalizedUnknown(), ""},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			model := formDefinitionModel{
				Name:           types.StringValue("form"),
				Owner:          &common.ObjectRefModel{Type: types.StringValue("IDENTITY"), ID: types.StringValue("id")},
				FormInput:      types.ListNull(formInputObjectType),
				FormConditions: types.ListNull(formConditionObjectType),
				FormElements:   jsontypes.NewNormalizedNull(),
				FormButtons:    tc.value,
			}

			api, diags := model.ToAPI(context.Background())
			if diags.HasError() {
				t.Fatalf("ToAPI: %v", diags)
			}
			body, err := json.Marshal(api)
			if err != nil {
				t.Fatal(err)
			}

			if tc.want == "" {
				if strings.Contains(string(body), "formButtons") {
					t.Errorf("formButtons should be absent, got %s", body)
				}
			} else if !strings.Contains(string(body), tc.want) {
				t.Errorf("body %s does not contain %s", body, tc.want)
			}
		})
	}
}

func TestFormButtonsFromAPI(t *testing.T) {
	var api client.FormDefinitionAPI
	if err := json.Unmarshal([]byte(`{"formButtons":`+testButtons+`}`), &api); err != nil {
		t.Fatal(err)
	}

	var model formDefinitionModel
	if diags := model.FromAPI(context.Background(), api); diags.HasError() {
		t.Fatalf("FromAPI: %v", diags)
	}

	equal, diags := model.FormButtons.StringSemanticEquals(context.Background(), jsontypes.NewNormalizedValue(testButtons))
	if diags.HasError() || !equal {
		t.Errorf("form_buttons = %s, want %s", model.FormButtons, testButtons)
	}

	if diags := model.FromAPI(context.Background(), client.FormDefinitionAPI{}); diags.HasError() {
		t.Fatalf("FromAPI: %v", diags)
	}
	if !model.FormButtons.IsNull() {
		t.Errorf("form_buttons = %s, want null", model.FormButtons)
	}
}

func TestFormButtonsPatch(t *testing.T) {
	base := formDefinitionModel{
		Owner:          &common.ObjectRefModel{},
		FormInput:      types.ListNull(formInputObjectType),
		FormConditions: types.ListNull(formConditionObjectType),
		FormElements:   jsontypes.NewNormalizedNull(),
		FormButtons:    jsontypes.NewNormalizedNull(),
	}
	plan := base
	plan.FormButtons = jsontypes.NewNormalizedValue(testButtons)

	ops, diags := plan.ToPatchOperations(context.Background(), &base)
	if diags.HasError() {
		t.Fatalf("ToPatchOperations: %v", diags)
	}
	if len(ops) != 1 || ops[0].Op != "add" || ops[0].Path != "/formButtons" {
		t.Errorf("ops = %+v, want one add on /formButtons", ops)
	}
}
