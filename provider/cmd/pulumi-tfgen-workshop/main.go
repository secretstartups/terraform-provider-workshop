// Command pulumi-tfgen-workshop generates the Pulumi package schema
// (schema.json) and language SDKs for the bridged Workshop provider.
package main

import (
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfgen"

	pulumiworkshop "github.com/secretstartups/terraform-provider-workshop/provider"
)

func main() {
	tfgen.Main("workshop", pulumiworkshop.Provider())
}
