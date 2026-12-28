// Package client wraps the generated Workshop API client (client.gen.go,
// produced by oapi-codegen from openapi/openapi.filtered.json — see
// tools/tools.go) with the auth Workshop expects: a bearer token and an
// optional x-organization-id header, matching workshop-mcp's client
// (workshop-mcp/src/client.ts) in the main Workshop monorepo.
package client

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
)

// Config holds the provider-level settings needed to talk to the Workshop
// API.
type Config struct {
	Endpoint       string
	APIToken       string
	OrganizationID string
}

// apiVersionSuffix matches a trailing `/api/v<N>` on a configured endpoint.
// Every operation path baked into the generated client (client.gen.go, from
// openapi.filtered.json) already starts with `/api/v1` — that's the actual
// path Nest's global prefix puts in the OpenAPI document workshop-be serves.
// Workshop's other clients (e.g. workshop-mcp's WORKSHOP_API_URL) instead
// expect that prefix *in* the configured base URL, since they build request
// paths themselves without it. Stripping it here means the same
// WORKSHOP_API_URL value works for both, instead of silently doubling into
// ".../api/v1/api/v1/...".
var apiVersionSuffix = regexp.MustCompile(`/api/v\d+/?$`)

// New builds a ClientWithResponses configured with Workshop's bearer-token
// auth and, when set, the active-organization header.
func New(cfg Config) (*ClientWithResponses, error) {
	server := apiVersionSuffix.ReplaceAllString(cfg.Endpoint, "")

	editors := []ClientOption{
		WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", cfg.APIToken))
			req.Header.Set("x-workshop-client", "terraform-provider-workshop")
			if cfg.OrganizationID != "" {
				req.Header.Set("x-organization-id", cfg.OrganizationID)
			}
			return nil
		}),
	}

	return NewClientWithResponses(server, editors...)
}
