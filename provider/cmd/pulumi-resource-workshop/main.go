// Command pulumi-resource-workshop is the Pulumi resource provider plugin
// binary for the Workshop package, bridged from terraform-provider-workshop.
package main

import (
	"context"
	_ "embed"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"

	pulumiworkshop "github.com/secretstartups/terraform-provider-workshop/provider"
)

//go:embed schema.json
var schema []byte

func main() {
	meta := tfbridge.ProviderMetadata{PackageSchema: schema}
	tfbridge.Main(context.Background(), "workshop", pulumiworkshop.Provider(), meta)
}
