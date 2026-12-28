// Package pulumi wires this repo's Terraform Plugin Framework provider
// (internal/provider) into a Pulumi provider via pulumi-terraform-bridge,
// so that both the Terraform and Pulumi ecosystems are generated from the
// same Go resource/schema implementations.
package pulumi

import (
	_ "embed"
	"unicode"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"
	shimtfbridge "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"

	"github.com/secretstartups/terraform-provider-workshop/internal/provider"
)

//go:embed cmd/pulumi-resource-workshop/bridge-metadata.json
var bridgeMetadata []byte

const workshopPkg = "workshop"

// lowerFirst mirrors the convention used by other bridged providers (e.g.
// pulumi-random): the module portion of a token is "index/<camelName>" with
// the member itself PascalCased.
func lowerFirst(s string) string {
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

func resourceToken(tfResourceName string) tokens.Type {
	// tfResourceName is e.g. "workshop_service_environment"; drop the
	// package prefix and title-case the remainder for the Pulumi token.
	name := tfResourceName[len("workshop_"):]
	pascal := snakeToPascal(name)
	return tokens.Type(workshopPkg + ":index/" + lowerFirst(pascal) + ":" + pascal)
}

func dataSourceToken(tfDataSourceName string) tokens.ModuleMember {
	name := tfDataSourceName[len("workshop_"):]
	pascal := "Get" + snakeToPascal(name)
	return tokens.ModuleMember(workshopPkg + ":index/" + lowerFirst(pascal) + ":" + pascal)
}

func snakeToPascal(s string) string {
	out := make([]byte, 0, len(s))
	upperNext := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' {
			upperNext = true
			continue
		}
		if upperNext && c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		upperNext = false
		out = append(out, c)
	}
	return string(out)
}

// Provider returns the bridged Pulumi provider metadata for the Workshop
// Terraform provider. Resource/data-source coverage must be kept in sync
// with internal/provider's RegisterResources/RegisterDataSources lists.
func Provider() shimtfbridge.ProviderInfo {
	p := provider.New("dev")()

	tfResources := []string{
		"workshop_organization",
		"workshop_project",
		"workshop_environment",
		"workshop_service",
		"workshop_service_environment",
		"workshop_service_variable",
		"workshop_domain",
		"workshop_domain_dns_record",
		"workshop_api_token",
		"workshop_team",
		"workshop_team_member",
		"workshop_role",
		"workshop_cluster",
	}
	resources := make(map[string]*shimtfbridge.ResourceInfo, len(tfResources))
	for _, tfName := range tfResources {
		resources[tfName] = &shimtfbridge.ResourceInfo{Tok: resourceToken(tfName)}
	}

	tfDataSources := []string{
		"workshop_organization",
		"workshop_project",
		"workshop_secret",
	}
	dataSources := make(map[string]*shimtfbridge.DataSourceInfo, len(tfDataSources))
	for _, tfName := range tfDataSources {
		dataSources[tfName] = &shimtfbridge.DataSourceInfo{Tok: dataSourceToken(tfName)}
	}

	return shimtfbridge.ProviderInfo{
		Name:        workshopPkg,
		P:           tfbridge.ShimProvider(p),
		Description: "A Pulumi package for managing Workshop resources, bridged from terraform-provider-workshop.",
		Keywords:    []string{"pulumi", "workshop"},
		License:     "MPL-2.0",
		Repository:  "https://github.com/secretstartups/terraform-provider-workshop",
		Version:     "0.0.0-dev",

		Resources:    resources,
		DataSources:  dataSources,
		MetadataInfo: shimtfbridge.NewProviderMetadata(bridgeMetadata),

		JavaScript: &shimtfbridge.JavaScriptInfo{
			Dependencies: map[string]string{
				"@pulumi/pulumi": "^3.0.0",
			},
		},
	}
}
