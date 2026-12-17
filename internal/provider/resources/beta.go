package resources

import (
	"fmt"

	"github.com/astronomer/terraform-provider-astro/internal/provider/models"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// betaResourceNotice starts the description of every beta resource, so the docs label it.
const betaResourceNotice = "~> **Beta.** This resource manages an Astro feature that is still taking shape. Its schema " +
	"and behavior can change, or it can be removed, in any release of the provider, including a minor or patch " +
	"release. Pin the provider version, and read the release notes before you upgrade. To use it, set " +
	"`enable_beta_resources = true` in the provider block.\n\n"

// requireBetaResources adds an error, and returns false, when the provider was not configured with
// enable_beta_resources.
func requireBetaResources(apiClients models.ApiClientsModel, typeName string, diags *diag.Diagnostics) bool {
	if apiClients.BetaResourcesEnabled {
		return true
	}
	diags.AddError(
		"Beta resource not enabled",
		fmt.Sprintf("%s is a beta resource. Its schema and behavior can change in any release of the provider. "+
			"To use it, set `enable_beta_resources = true` in the provider block.", typeName),
	)
	return false
}
