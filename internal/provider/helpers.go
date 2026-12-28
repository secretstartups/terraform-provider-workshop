package provider

import (
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// stringValue converts an optional API string (a nullable/omittable field in
// the generated client) into its Terraform types.String equivalent.
func stringValue(v *string) types.String {
	if v == nil {
		return types.StringNull()
	}
	return types.StringValue(*v)
}

// optionalString returns nil for an unset/null Terraform string attribute,
// otherwise a pointer to its value — the shape the generated client's
// `*string`-typed DTO fields expect.
func optionalString(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

// optionalFloat32 converts an optional/unset Terraform Int64 attribute into a
// *float32 — the shape the generated client's numeric DTO fields expect
// (oapi-codegen renders OpenAPI `number` as float32 regardless of the
// underlying integer semantics).
func optionalFloat32(v types.Int64) *float32 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	f := float32(v.ValueInt64())
	return &f
}

// optionalBool returns nil for an unset/unknown Terraform bool attribute,
// otherwise a pointer to its value — the shape the generated client's
// `*bool`-typed DTO fields expect.
func optionalBool(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	b := v.ValueBool()
	return &b
}

// httpError formats a non-2xx Workshop API response for a Diagnostics error.
func httpError(action string, httpResp *http.Response, body []byte) string {
	return fmt.Sprintf("%s: Workshop API returned %s: %s", action, httpResp.Status, string(body))
}

func isSuccess(statusCode int) bool {
	return statusCode >= 200 && statusCode < 300
}
