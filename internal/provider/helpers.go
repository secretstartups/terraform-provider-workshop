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

// httpError formats a non-2xx Workshop API response for a Diagnostics error.
func httpError(action string, httpResp *http.Response, body []byte) string {
	return fmt.Sprintf("%s: Workshop API returned %s: %s", action, httpResp.Status, string(body))
}

func isSuccess(statusCode int) bool {
	return statusCode >= 200 && statusCode < 300
}
