package schemas

import (
	"regexp"

	"github.com/astronomer/terraform-provider-astro/internal/provider/validators"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

func ProviderSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"token": schema.StringAttribute{
			Optional:            true,
			Sensitive:           true,
			MarkdownDescription: "Astro API Token. Can be set with an `ASTRO_API_TOKEN` env var.",
		},
		"organization_id": schema.StringAttribute{
			Required:            true,
			MarkdownDescription: "Organization ID this provider will operate on.",
			Validators: []validator.String{
				validators.IsCuid(),
			},
		},
		"host": schema.StringAttribute{
			Optional:            true,
			MarkdownDescription: "API host to use for the provider. Default is `https://api.astronomer.io`",
			Validators: []validator.String{
				stringvalidator.RegexMatches(regexp.MustCompile(`^https://(pr\d+)?api.astronomer(-(dev|stage))?.io$`),
					"must be a valid Astronomer API host such as `https://api.astronomer.io`"),
			},
		},
		"enable_beta_resources": schema.BoolAttribute{
			Optional: true,
			MarkdownDescription: "Set to `true` to use beta resources, such as `astro_routine`. Beta resources manage " +
				"Astro features that are still taking shape. Their schema and behavior can change, or they can be " +
				"removed, in any release, including a minor or patch release. Default is `false`.",
		},
	}
}
